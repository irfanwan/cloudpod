package marketplace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"clouddeck/api/internal/wallet"
)

// CatalogCache abstracts optional Redis JSON caching for read-heavy AI catalog queries.
type CatalogCache interface {
	GetJSON(ctx context.Context, key string, dst any) bool
	SetJSON(ctx context.Context, key string, val any, ttl time.Duration)
}

// Service orchestrates AI product catalog, prompt execution, usage recording, and safe wallet billing.
type Service struct {
	repo      Repository
	walletSvc *wallet.Service
	provider  AIProvider
	cache     CatalogCache
}

func NewService(repo Repository, walletSvc *wallet.Service, provider AIProvider) *Service {
	return &Service{
		repo:      repo,
		walletSvc: walletSvc,
		provider:  provider,
	}
}

func (s *Service) IntegrationMode() string {
	return s.provider.Mode()
}

func (s *Service) SetCache(c CatalogCache) {
	s.cache = c
}

const productsCacheKey = "catalog:ai_products:v1"

func (s *Service) ListProducts(ctx context.Context) ([]Product, error) {
	if s.cache != nil {
		var cached []Product
		if s.cache.GetJSON(ctx, productsCacheKey, &cached) && len(cached) > 0 {
			return cached, nil
		}
	}
	products, err := s.repo.ListActiveProducts(ctx)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.SetJSON(ctx, productsCacheKey, products, 5*time.Minute)
	}
	return products, nil
}

func (s *Service) ListUsages(ctx context.Context, userID uuid.UUID, limit int) ([]Usage, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListUsagesByUser(ctx, userID, limit)
}

// ExecuteUsage validates the active product & prompt, checks balance before calling the AI provider,
// and debits the wallet atomically ONLY when the AI call succeeds (failed calls never charge the user).
func (s *Service) ExecuteUsage(ctx context.Context, userID uuid.UUID, input ExecuteUsageInput) (ExecuteUsageResult, error) {
	prompt := strings.TrimSpace(input.Prompt)
	if len(prompt) == 0 || len(prompt) > MaxPromptLength {
		return ExecuteUsageResult{}, ErrInvalidPrompt
	}

	product, err := s.repo.FindActiveProductBySlug(ctx, strings.TrimSpace(input.ProductSlug))
	if err != nil {
		return ExecuteUsageResult{}, err
	}

	priceIDR := product.PricePerUnitIDR
	if priceIDR > 0 {
		w, err := s.walletSvc.GetWallet(ctx, userID)
		if err != nil {
			return ExecuteUsageResult{}, err
		}
		if w.BalanceIDR < priceIDR {
			return ExecuteUsageResult{}, ErrInsufficientBalance
		}
	}

	genRes, err := s.provider.Generate(ctx, product.Model, prompt)
	if err != nil {
		// Record failed usage with 0 charge — NEVER debit wallet on failed AI execution.
		_, _ = s.repo.CreateUsage(ctx, userID, product.ID, UsageStatusFailed, 0, 0, nil)
		return ExecuteUsageResult{}, err
	}

	chargedIDR := int64(0)
	if priceIDR > 0 {
		desc := fmt.Sprintf("AI usage: %s (%s)", product.Name, s.provider.Mode())
		debitRef := "AI-" + strings.ToUpper(uuid.NewString()[:12])
		_, err := s.walletSvc.Debit(ctx, wallet.LedgerMutationInput{
			UserID:      userID,
			Type:        wallet.TxTypePurchase,
			AmountIDR:   priceIDR,
			Reference:   debitRef,
			Description: &desc,
		})
		if err != nil {
			if errors.Is(err, wallet.ErrInsufficientBalance) {
				_, _ = s.repo.CreateUsage(ctx, userID, product.ID, UsageStatusFailed, 0, 0, nil)
				return ExecuteUsageResult{}, ErrInsufficientBalance
			}
			return ExecuteUsageResult{}, err
		}
		chargedIDR = priceIDR
	}

	var reqIDPtr *string
	if genRes.ProviderRequestID != "" {
		id := genRes.ProviderRequestID
		reqIDPtr = &id
	}

	usage, err := s.repo.CreateUsage(ctx, userID, product.ID, UsageStatusSucceeded, genRes.Units, chargedIDR, reqIDPtr)
	if err != nil {
		return ExecuteUsageResult{}, err
	}
	usage.ProductSlug = product.Slug
	usage.ProductName = product.Name

	return ExecuteUsageResult{
		Usage:            usage,
		OutputText:       genRes.OutputText,
		Integration:      s.provider.Mode(),
		ChargedAmountIDR: chargedIDR,
	}, nil
}

func (s *Service) ListChatSessions(ctx context.Context, userID uuid.UUID) ([]ChatSession, error) {
	return s.repo.ListChatSessionsByUser(ctx, userID, 50)
}

func (s *Service) GetChatSession(ctx context.Context, userID, sessionID uuid.UUID) (ChatSession, []ChatMessage, error) {
	sess, err := s.repo.FindChatSessionByIDForUser(ctx, sessionID, userID)
	if err != nil {
		return ChatSession{}, nil, err
	}
	msgs, err := s.repo.ListChatMessagesBySession(ctx, sessionID, 200)
	if err != nil {
		return ChatSession{}, nil, err
	}
	return sess, msgs, nil
}

func (s *Service) DeleteChatSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.repo.DeleteChatSessionByIDForUser(ctx, sessionID, userID)
}

func deriveChatTitle(message string) string {
	clean := strings.Join(strings.Fields(message), " ")
	runes := []rune(clean)
	if len(runes) > 56 {
		return string(runes[:56]) + "..."
	}
	if len(runes) == 0 {
		return "New Chat"
	}
	return clean
}

// SendChatMessage sends a multi-turn message to the selected AI product,
// charging the wallet ONLY when the provider succeeds.
func (s *Service) SendChatMessage(ctx context.Context, userID uuid.UUID, input SendChatMessageInput) (SendChatMessageResult, error) {
	msgText := strings.TrimSpace(input.Message)
	if len(msgText) == 0 || len(msgText) > MaxPromptLength {
		return SendChatMessageResult{}, ErrInvalidPrompt
	}

	product, err := s.repo.FindActiveProductBySlug(ctx, strings.TrimSpace(input.ProductSlug))
	if err != nil {
		return SendChatMessageResult{}, err
	}

	priceIDR := product.PricePerUnitIDR
	if priceIDR > 0 {
		w, err := s.walletSvc.GetWallet(ctx, userID)
		if err != nil {
			return SendChatMessageResult{}, err
		}
		if w.BalanceIDR < priceIDR {
			return SendChatMessageResult{}, ErrInsufficientBalance
		}
	}

	var existingSession *ChatSession
	turns := make([]ChatTurn, 0, 21)
	if strings.TrimSpace(input.SessionID) != "" {
		sessID, err := uuid.Parse(strings.TrimSpace(input.SessionID))
		if err != nil {
			return SendChatMessageResult{}, ErrChatSessionNotFound
		}
		sess, err := s.repo.FindChatSessionByIDForUser(ctx, sessID, userID)
		if err != nil {
			return SendChatMessageResult{}, err
		}
		existingSession = &sess

		history, err := s.repo.ListChatMessagesBySession(ctx, sess.ID, 20)
		if err != nil {
			return SendChatMessageResult{}, err
		}
		for _, h := range history {
			turns = append(turns, ChatTurn{Role: h.Role, Text: h.Content})
		}
	}
	turns = append(turns, ChatTurn{Role: "user", Text: msgText})

	genRes, err := s.provider.GenerateChat(ctx, product.Model, turns)
	if err != nil {
		_, _ = s.repo.CreateUsage(ctx, userID, product.ID, UsageStatusFailed, 0, 0, nil)
		return SendChatMessageResult{}, err
	}

	chargedIDR := int64(0)
	if priceIDR > 0 {
		desc := fmt.Sprintf("AI Chat: %s", product.Name)
		debitRef := "AIC-" + strings.ToUpper(uuid.NewString()[:12])
		_, err := s.walletSvc.Debit(ctx, wallet.LedgerMutationInput{
			UserID:      userID,
			Type:        wallet.TxTypePurchase,
			AmountIDR:   priceIDR,
			Reference:   debitRef,
			Description: &desc,
		})
		if err != nil {
			if errors.Is(err, wallet.ErrInsufficientBalance) {
				_, _ = s.repo.CreateUsage(ctx, userID, product.ID, UsageStatusFailed, 0, 0, nil)
				return SendChatMessageResult{}, ErrInsufficientBalance
			}
			return SendChatMessageResult{}, err
		}
		chargedIDR = priceIDR
	}

	var reqIDPtr *string
	if genRes.ProviderRequestID != "" {
		id := genRes.ProviderRequestID
		reqIDPtr = &id
	}
	_, _ = s.repo.CreateUsage(ctx, userID, product.ID, UsageStatusSucceeded, genRes.Units, chargedIDR, reqIDPtr)

	var sess ChatSession
	if existingSession == nil {
		created, err := s.repo.CreateChatSession(ctx, userID, product.ID, deriveChatTitle(msgText))
		if err != nil {
			return SendChatMessageResult{}, err
		}
		created.ProductSlug = product.Slug
		created.ProductName = product.Name
		sess = created
	} else {
		_ = s.repo.UpdateChatSessionProductAndTouch(ctx, existingSession.ID, product.ID)
		sess = *existingSession
		sess.ProductID = product.ID
		sess.ProductSlug = product.Slug
		sess.ProductName = product.Name
	}

	userMsg, err := s.repo.CreateChatMessage(ctx, sess.ID, "user", msgText, 0)
	if err != nil {
		return SendChatMessageResult{}, err
	}
	assistantMsg, err := s.repo.CreateChatMessage(ctx, sess.ID, "assistant", genRes.OutputText, chargedIDR)
	if err != nil {
		return SendChatMessageResult{}, err
	}

	return SendChatMessageResult{
		Session:          sess,
		UserMessage:      userMsg,
		AssistantMessage: assistantMsg,
		ChargedAmountIDR: chargedIDR,
	}, nil
}

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) ListAPIKeys(ctx context.Context, userID uuid.UUID) ([]APIKey, error) {
	return s.repo.ListAPIKeysByUser(ctx, userID)
}

func (s *Service) CreateAPIKey(ctx context.Context, userID uuid.UUID, input CreateAPIKeyInput) (CreateAPIKeyResult, error) {
	name := strings.TrimSpace(input.Name)
	if len(name) < 2 || len(name) > 80 {
		return CreateAPIKeyResult{}, ErrInvalidKeyName
	}

	rawBytes := make([]byte, 24)
	if _, err := rand.Read(rawBytes); err != nil {
		return CreateAPIKeyResult{}, fmt.Errorf("generate api key: %w", err)
	}
	secret := "cp_live_" + hex.EncodeToString(rawBytes)
	prefix := secret[:16]
	hash := hashAPIKey(secret)

	created, err := s.repo.CreateAPIKey(ctx, userID, name, prefix, hash)
	if err != nil {
		return CreateAPIKeyResult{}, err
	}
	return CreateAPIKeyResult{
		APIKey:    created,
		SecretKey: secret,
	}, nil
}

func (s *Service) DeleteAPIKey(ctx context.Context, userID, keyID uuid.UUID) error {
	return s.repo.DeleteAPIKeyByIDForUser(ctx, keyID, userID)
}

// ExecuteExternalAPI authenticates a Bearer API key (cp_live_...), runs the AI product,
// bills the key owner's wallet atomically, and updates last_used_at.
func (s *Service) ExecuteExternalAPI(ctx context.Context, rawKey string, input ExecuteUsageInput) (ExecuteUsageResult, error) {
	cleanKey := strings.TrimSpace(rawKey)
	if !strings.HasPrefix(cleanKey, "cp_live_") || len(cleanKey) < 24 {
		return ExecuteUsageResult{}, ErrInvalidAPIKey
	}

	keyRec, err := s.repo.FindAPIKeyByHash(ctx, hashAPIKey(cleanKey))
	if err != nil {
		return ExecuteUsageResult{}, err
	}

	res, err := s.ExecuteUsage(ctx, keyRec.UserID, input)
	if err != nil {
		return ExecuteUsageResult{}, err
	}
	_ = s.repo.TouchAPIKeyLastUsed(ctx, keyRec.ID)
	return res, nil
}
