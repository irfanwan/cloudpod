package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"clouddeck/api/internal/wallet"
)

// Service orchestrates top-up creation and verified webhook settlement.
type Service struct {
	repo           Repository
	walletSvc      *wallet.Service
	provider       PaymentProvider
	verifier       *WebhookVerifier
	frontendOrigin string
	nowFn          func() time.Time
}

func NewService(
	repo Repository,
	walletSvc *wallet.Service,
	provider PaymentProvider,
	verifier *WebhookVerifier,
	frontendOrigin string,
) *Service {
	return &Service{
		repo:           repo,
		walletSvc:      walletSvc,
		provider:       provider,
		verifier:       verifier,
		frontendOrigin: strings.TrimRight(frontendOrigin, "/"),
		nowFn:          func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) IntegrationMode() string {
	return s.provider.Mode()
}

// CreateTopup validates the requested amount against the server allowlist,
// creates a pending transaction FIRST (without adding balance), and then creates a Sumopod payment link.
func (s *Service) CreateTopup(ctx context.Context, userID uuid.UUID, input CreateTopupInput) (TopupResult, error) {
	if !isAllowedAmount(input.AmountIDR) {
		return TopupResult{}, ErrInvalidTopupAmount
	}

	method := strings.ToUpper(strings.TrimSpace(input.PaymentMethod))
	if method == "" {
		method = "QRIS"
	}
	if !AllowedPaymentMethods[method] {
		return TopupResult{}, ErrInvalidPaymentMethod
	}

	reference := fmt.Sprintf("TOPUP-%s-%s", s.nowFn().Format("20060102"), strings.ToUpper(uuid.NewString()[:8]))
	description := fmt.Sprintf("Wallet top-up Rp %d via %s (%s)", input.AmountIDR, method, s.provider.Mode())

	pendingTx, err := s.repo.CreatePendingTopup(ctx, userID, input.AmountIDR, reference, s.provider.Name(), description)
	if err != nil {
		return TopupResult{}, err
	}

	providerReq := CreatePaymentRequest{
		OrderID:               reference,
		Amount:                input.AmountIDR,
		Currency:              "IDR",
		ExpiresInHours:        1,
		PaymentMethodTypeCode: method,
	}
	// Sumopod's redirecturl validator rejects http://localhost return URLs;
	// only send optional return URLs when FRONTEND_ORIGIN is a public HTTPS origin.
	if strings.HasPrefix(strings.ToLower(s.frontendOrigin), "https://") {
		providerReq.SuccessReturnURL = s.frontendOrigin + "/?topup=returned&ref=" + reference
		providerReq.CancelReturnURL = s.frontendOrigin + "/?topup=cancelled&ref=" + reference
	}

	providerResp, err := s.provider.CreatePayment(ctx, providerReq)
	if err != nil {
		_ = s.repo.UpdatePendingTopupStatus(ctx, pendingTx.ID, wallet.TxStatusFailed, nil)
		return TopupResult{}, err
	}

	if providerResp.PaymentID != "" {
		if updated, attachErr := s.repo.AttachProviderReference(ctx, pendingTx.ID, providerResp.PaymentID); attachErr == nil {
			pendingTx = updated
		}
	}

	return TopupResult{
		Transaction:    pendingTx,
		Integration:    s.provider.Mode(),
		PaymentLinkURL: providerResp.PaymentLinkURL,
		PaymentCode:    providerResp.PaymentCode,
		FeeIDR:         providerResp.Fee,
		NetAmountIDR:   providerResp.NetAmount,
		ExpiresAt:      providerResp.ExpiresAt,
	}, nil
}

func (s *Service) GetTopup(ctx context.Context, userID, txID uuid.UUID) (wallet.Transaction, error) {
	return s.repo.FindTopupByIDForUser(ctx, txID, userID)
}

// HandleSumopodWebhook verifies authenticity, enforces idempotency, validates order_id and amount
// against internal records, and credits the wallet atomically ONLY on verified payment.completed.
func (s *Service) HandleSumopodWebhook(ctx context.Context, headers WebhookHeaders, rawBody []byte) (WebhookResult, error) {
	if err := s.verifier.Verify(headers, rawBody); err != nil {
		return WebhookResult{}, err
	}

	var payload WebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return WebhookResult{}, fmt.Errorf("invalid webhook payload json: %w", err)
	}

	providerName := s.provider.Name()
	var eventIDPtr *string
	if strings.TrimSpace(headers.SvixID) != "" {
		id := strings.TrimSpace(headers.SvixID)
		eventIDPtr = &id

		alreadySeen, err := s.repo.HasProcessedEvent(ctx, providerName, id)
		if err != nil {
			return WebhookResult{}, err
		}
		if alreadySeen {
			return WebhookResult{
				Status:   "duplicate_ignored",
				Reason:   "event_already_processed",
				OrderID:  payload.Data.OrderID,
				Credited: false,
			}, nil
		}
	}

	redacted, _ := json.Marshal(map[string]any{
		"event_type":     payload.EventType,
		"payment_id":     payload.Data.PaymentID,
		"order_id":       payload.Data.OrderID,
		"amount":         payload.Data.Amount,
		"status":         payload.Data.Status,
		"payment_method": payload.Data.PaymentMethod,
	})
	now := s.nowFn()

	// Handle Sumopod's "Save & Test" event cleanly without touching any wallet.
	if payload.EventType == EventPaymentTest {
		_ = s.repo.RecordPaymentEvent(ctx, PaymentEventRecord{
			Provider:         providerName,
			ProviderEventID:  eventIDPtr,
			EventType:        payload.EventType,
			ProcessingStatus: "processed",
			ProcessedAt:      &now,
			PayloadRedacted:  redacted,
		})
		return WebhookResult{Status: "ok", Reason: "test_event_acknowledged", Credited: false}, nil
	}

	// Never trust user_id from webhook; always resolve ownership via internal transaction reference.
	internalTx, err := s.repo.FindTopupByReference(ctx, payload.Data.OrderID)
	if err != nil {
		if errors.Is(err, ErrTopupNotFound) {
			_ = s.repo.RecordPaymentEvent(ctx, PaymentEventRecord{
				Provider:         providerName,
				ProviderEventID:  eventIDPtr,
				EventType:        payload.EventType,
				ProcessingStatus: "ignored",
				ProcessedAt:      &now,
				PayloadRedacted:  redacted,
			})
			return WebhookResult{
				Status:   "ignored",
				Reason:   "unknown_order",
				OrderID:  payload.Data.OrderID,
				Credited: false,
			}, nil
		}
		return WebhookResult{}, err
	}

	txID := internalTx.ID

	switch payload.EventType {
	case EventPaymentCompleted:
		// Validate amount and status strictly against internal pending transaction.
		if payload.Data.Amount != internalTx.AmountIDR || !strings.EqualFold(payload.Data.Status, "completed") {
			_ = s.repo.RecordPaymentEvent(ctx, PaymentEventRecord{
				Provider:         providerName,
				ProviderEventID:  eventIDPtr,
				TransactionID:    &txID,
				EventType:        payload.EventType,
				ProcessingStatus: "failed",
				ProcessedAt:      &now,
				PayloadRedacted:  redacted,
			})
			return WebhookResult{
				Status:   "rejected",
				Reason:   "amount_or_status_mismatch",
				OrderID:  payload.Data.OrderID,
				Credited: false,
			}, nil
		}

		var providerRefPtr *string
		if payload.Data.PaymentID != "" {
			ref := payload.Data.PaymentID
			providerRefPtr = &ref
		}

		creditRes, err := s.walletSvc.Credit(ctx, wallet.LedgerMutationInput{
			UserID:            internalTx.UserID,
			Type:              wallet.TxTypeTopup,
			AmountIDR:         internalTx.AmountIDR,
			Reference:         internalTx.Reference,
			Provider:          &providerName,
			ProviderReference: providerRefPtr,
		})
		if err != nil {
			_ = s.repo.RecordPaymentEvent(ctx, PaymentEventRecord{
				Provider:         providerName,
				ProviderEventID:  eventIDPtr,
				TransactionID:    &txID,
				EventType:        payload.EventType,
				ProcessingStatus: "failed",
				ProcessedAt:      &now,
				PayloadRedacted:  redacted,
			})
			return WebhookResult{}, err
		}

		_ = s.repo.RecordPaymentEvent(ctx, PaymentEventRecord{
			Provider:         providerName,
			ProviderEventID:  eventIDPtr,
			TransactionID:    &txID,
			EventType:        payload.EventType,
			ProcessingStatus: "processed",
			ProcessedAt:      &now,
			PayloadRedacted:  redacted,
		})

		if creditRes.AlreadyApplied {
			return WebhookResult{
				Status:   "duplicate_ignored",
				Reason:   "transaction_already_settled",
				OrderID:  internalTx.Reference,
				Credited: false,
			}, nil
		}

		return WebhookResult{
			Status:   "credited",
			OrderID:  internalTx.Reference,
			Credited: true,
		}, nil

	case EventPaymentFailed, EventPaymentExpired:
		targetStatus := wallet.TxStatusFailed
		if payload.EventType == EventPaymentExpired {
			targetStatus = wallet.TxStatusCancelled
		}
		var providerRefPtr *string
		if payload.Data.PaymentID != "" {
			ref := payload.Data.PaymentID
			providerRefPtr = &ref
		}
		if err := s.repo.UpdatePendingTopupStatus(ctx, internalTx.ID, targetStatus, providerRefPtr); err != nil {
			return WebhookResult{}, err
		}
		_ = s.repo.RecordPaymentEvent(ctx, PaymentEventRecord{
			Provider:         providerName,
			ProviderEventID:  eventIDPtr,
			TransactionID:    &txID,
			EventType:        payload.EventType,
			ProcessingStatus: "processed",
			ProcessedAt:      &now,
			PayloadRedacted:  redacted,
		})
		return WebhookResult{
			Status:   "updated_" + targetStatus,
			OrderID:  internalTx.Reference,
			Credited: false,
		}, nil

	default:
		_ = s.repo.RecordPaymentEvent(ctx, PaymentEventRecord{
			Provider:         providerName,
			ProviderEventID:  eventIDPtr,
			TransactionID:    &txID,
			EventType:        payload.EventType,
			ProcessingStatus: "ignored",
			ProcessedAt:      &now,
			PayloadRedacted:  redacted,
		})
		return WebhookResult{
			Status:   "ignored",
			Reason:   "unhandled_event_type",
			OrderID:  internalTx.Reference,
			Credited: false,
		}, nil
	}
}

func isAllowedAmount(amount int64) bool {
	return amount >= MinTopupAmountIDR && amount <= MaxTopupAmountIDR
}
