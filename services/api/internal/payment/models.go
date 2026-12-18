package payment

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"clouddeck/api/internal/wallet"
)

const (
	ProviderSumopodSandbox = "sumopod_sandbox"

	MinTopupAmountIDR int64 = 10_000
	MaxTopupAmountIDR int64 = 10_000_000

	EventPaymentCompleted = "payment.completed"
	EventPaymentFailed    = "payment.failed"
	EventPaymentExpired   = "payment.expired"
	EventPaymentTest      = "payment.test"
)

// AllowedTopupAmountsIDR defines the quick-pick top-up presets returned to the frontend.
var AllowedTopupAmountsIDR = []int64{
	25_000,
	50_000,
	100_000,
}

// AllowedPaymentMethods lists supported Sumopod Managed Payment method codes.
var AllowedPaymentMethods = map[string]bool{
	"QRIS":         true,
	"QRIS_INSTANT": true,
}

var (
	ErrProviderNotConfigured = errors.New("payment provider credentials are not configured")
	ErrWebhookNotConfigured  = errors.New("webhook verification secret is not configured")
	ErrInvalidWebhookAuth    = errors.New("invalid webhook signature or token")
	ErrInvalidTopupAmount    = errors.New("top-up amount is not in the allowed options")
	ErrInvalidPaymentMethod  = errors.New("unsupported payment method")
	ErrTopupNotFound         = errors.New("top-up transaction not found")
	ErrProviderRequestFailed = errors.New("payment provider request failed")
)

// CreatePaymentRequest is sent to the external PaymentProvider adapter.
type CreatePaymentRequest struct {
	OrderID               string `json:"order_id"`
	Amount                int64  `json:"amount"`
	Currency              string `json:"currency"`
	ExpiresInHours        int    `json:"expires_in_hours,omitempty"`
	SuccessReturnURL      string `json:"success_return_url,omitempty"`
	CancelReturnURL       string `json:"cancel_return_url,omitempty"`
	PaymentMethodTypeCode string `json:"payment_method_type_code,omitempty"`
}

// CreatePaymentResponse matches Sumopod Managed Payment's official create payment response.
type CreatePaymentResponse struct {
	PaymentID      string `json:"payment_id"`
	OrderID        string `json:"order_id"`
	Amount         int64  `json:"amount"`
	Fee            int64  `json:"fee"`
	NetAmount      int64  `json:"net_amount"`
	PaymentLinkURL string `json:"payment_link_url"`
	PaymentCode    string `json:"payment_code,omitempty"`
	Status         string `json:"status"`
	ExpiresAt      string `json:"expires_at"`
}

// PaymentProvider decouples business logic from vendor-specific HTTP calls.
type PaymentProvider interface {
	Name() string
	Mode() string
	CreatePayment(ctx context.Context, req CreatePaymentRequest) (CreatePaymentResponse, error)
}

// CreateTopupInput is the authenticated user's request payload.
type CreateTopupInput struct {
	AmountIDR     int64  `json:"amount_idr"`
	PaymentMethod string `json:"payment_method"`
}

// TopupResult is returned by POST /api/v1/wallet/topups.
type TopupResult struct {
	Transaction    wallet.Transaction `json:"transaction"`
	Integration    string             `json:"integration"`
	PaymentLinkURL string             `json:"payment_link_url,omitempty"`
	PaymentCode    string             `json:"payment_code,omitempty"`
	FeeIDR         int64              `json:"fee_idr,omitempty"`
	NetAmountIDR   int64              `json:"net_amount_idr,omitempty"`
	ExpiresAt      string             `json:"expires_at,omitempty"`
}

// WebhookPayload matches Sumopod Managed Payment's official webhook JSON schema.
type WebhookPayload struct {
	EventType string             `json:"event_type"`
	Data      WebhookPaymentData `json:"data"`
}

type WebhookPaymentData struct {
	PaymentID     string `json:"payment_id"`
	OrderID       string `json:"order_id"`
	Amount        int64  `json:"amount"`
	Fee           int64  `json:"fee"`
	NetAmount     int64  `json:"net_amount"`
	Status        string `json:"status"`
	PaymentMethod string `json:"payment_method"`
	PaidAt        string `json:"paid_at,omitempty"`
	SettledAt     string `json:"settled_at,omitempty"`
	CompletedAt   string `json:"completed_at,omitempty"`
}

// WebhookHeaders captures raw headers needed for verification and idempotency.
type WebhookHeaders struct {
	SvixID        string
	SvixTimestamp string
	SvixSignature string
	WebhookToken  string
}

// WebhookResult summarizes webhook handling outcome.
type WebhookResult struct {
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	OrderID  string `json:"order_id,omitempty"`
	Credited bool   `json:"credited"`
}

// PaymentEventRecord is stored in payment_events for auditability without sensitive secrets.
type PaymentEventRecord struct {
	Provider         string
	ProviderEventID  *string
	TransactionID    *uuid.UUID
	EventType        string
	ProcessingStatus string
	ProcessedAt      *time.Time
	PayloadRedacted  []byte
}
