package marketplace

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	UsageStatusPending   = "pending"
	UsageStatusSucceeded = "succeeded"
	UsageStatusFailed    = "failed"

	MaxPromptLength = 2000
)

var (
	ErrProductNotFound     = errors.New("ai product not found or inactive")
	ErrChatSessionNotFound = errors.New("chat session not found")
	ErrAPIKeyNotFound      = errors.New("api key not found")
	ErrInvalidAPIKey       = errors.New("invalid or revoked api key")
	ErrInvalidKeyName      = errors.New("api key name must be between 2 and 80 characters")
	ErrInvalidPrompt       = errors.New("prompt must be between 1 and 2000 characters")
	ErrInsufficientBalance = errors.New("insufficient wallet balance for this AI product")
	ErrProviderFailed      = errors.New("ai provider request failed")
)

// Product represents an AI offering in the ai_products catalog.
type Product struct {
	ID              uuid.UUID `json:"id"`
	Slug            string    `json:"slug"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	Provider        string    `json:"provider"`
	Model           string    `json:"model"`
	PricePerUnitIDR int64     `json:"price_per_unit_idr"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Usage represents an immutable record in ai_usages.
type Usage struct {
	ID                uuid.UUID `json:"id"`
	UserID            uuid.UUID `json:"user_id"`
	ProductID         uuid.UUID `json:"product_id"`
	ProductSlug       string    `json:"product_slug,omitempty"`
	ProductName       string    `json:"product_name,omitempty"`
	Status            string    `json:"status"`
	Units             int64     `json:"units"`
	ChargedAmountIDR  int64     `json:"charged_amount_idr"`
	ProviderRequestID *string   `json:"provider_request_id,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

// ExecuteUsageInput is the payload for POST /api/v1/ai/usage.
type ExecuteUsageInput struct {
	ProductSlug string `json:"product_slug"`
	Prompt      string `json:"prompt"`
}

// ExecuteUsageResult is returned by POST /api/v1/ai/usage.
type ExecuteUsageResult struct {
	Usage            Usage  `json:"usage"`
	OutputText       string `json:"output_text"`
	Integration      string `json:"integration"`
	ChargedAmountIDR int64  `json:"charged_amount_idr"`
}

// GenerateResult is returned by an AIProvider implementation.
type GenerateResult struct {
	OutputText        string
	Units             int64
	ProviderRequestID string
}

// ChatTurn is a single conversational turn sent to an AIProvider.
type ChatTurn struct {
	Role string // "user" or "assistant"
	Text string
}

// ChatSession represents a persistent multi-turn AI chat conversation.
type ChatSession struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	ProductID   uuid.UUID `json:"product_id"`
	ProductSlug string    `json:"product_slug,omitempty"`
	ProductName string    `json:"product_name,omitempty"`
	Title       string    `json:"title"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ChatMessage represents a single user or assistant message in a ChatSession.
type ChatMessage struct {
	ID               uuid.UUID `json:"id"`
	SessionID        uuid.UUID `json:"session_id"`
	Role             string    `json:"role"`
	Content          string    `json:"content"`
	ChargedAmountIDR int64     `json:"charged_amount_idr"`
	CreatedAt        time.Time `json:"created_at"`
}

// SendChatMessageInput is the payload for POST /api/v1/ai/chats/send.
type SendChatMessageInput struct {
	SessionID   string `json:"session_id,omitempty"`
	ProductSlug string `json:"product_slug"`
	Message     string `json:"message"`
}

// SendChatMessageResult is returned by POST /api/v1/ai/chats/send.
type SendChatMessageResult struct {
	Session          ChatSession `json:"session"`
	UserMessage      ChatMessage `json:"user_message"`
	AssistantMessage ChatMessage `json:"assistant_message"`
	ChargedAmountIDR int64       `json:"charged_amount_idr"`
}

// APIKey represents a user-owned API key metadata record (hash is never returned).
type APIKey struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"user_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// CreateAPIKeyInput is the payload for POST /api/v1/ai/keys.
type CreateAPIKeyInput struct {
	Name string `json:"name"`
}

// CreateAPIKeyResult returns the newly created key metadata plus the one-time secret key.
type CreateAPIKeyResult struct {
	APIKey    APIKey `json:"api_key"`
	SecretKey string `json:"secret_key"`
}

// AIProvider decouples marketplace business logic from any specific AI vendor.
type AIProvider interface {
	Mode() string
	Generate(ctx context.Context, model, prompt string) (GenerateResult, error)
	GenerateChat(ctx context.Context, model string, turns []ChatTurn) (GenerateResult, error)
}
