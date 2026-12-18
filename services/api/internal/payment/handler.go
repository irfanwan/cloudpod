package payment

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/httpx"
)

const (
	maxTopupBodyBytes   = 16 * 1024
	maxWebhookBodyBytes = 64 * 1024
)

// Handler serves top-up and Sumopod webhook endpoints.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// GetTopupOptions returns server-configured top-up denominations and integration mode.
func (h *Handler) GetTopupOptions(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"amounts_idr":     AllowedTopupAmountsIDR,
		"min_amount_idr":  MinTopupAmountIDR,
		"max_amount_idr":  MaxTopupAmountIDR,
		"payment_methods": []string{"QRIS"},
		"integration":     h.service.IntegrationMode(),
	})
}

// CreateTopup handles POST /api/v1/wallet/topups.
func (h *Handler) CreateTopup(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxTopupBodyBytes)
	var input CreateTopupInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.CreateTopup(r.Context(), user.ID, input)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidTopupAmount):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_TOPUP_AMOUNT", "Top-up amount must be between Rp 10.000 and Rp 10.000.000.")
		case errors.Is(err, ErrInvalidPaymentMethod):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_PAYMENT_METHOD", "Selected payment method is not supported.")
		case errors.Is(err, ErrProviderNotConfigured):
			httpx.WriteError(w, http.StatusServiceUnavailable, "PAYMENT_NOT_CONFIGURED", "Payment gateway credentials are not configured on the server.")
		case errors.Is(err, ErrProviderRequestFailed):
			h.logger.Error("sumopod_create_payment_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusBadGateway, "PAYMENT_PROVIDER_ERROR", "Failed to create payment with provider.")
		default:
			h.logger.Error("create_topup_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, res)
}

// GetTopup handles GET /api/v1/wallet/topups/{id}.
func (h *Handler) GetTopup(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	txID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "Top-up ID must be a valid UUID.")
		return
	}

	tx, err := h.service.GetTopup(r.Context(), user.ID, txID)
	if err != nil {
		if errors.Is(err, ErrTopupNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "TOPUP_NOT_FOUND", "Top-up transaction not found.")
			return
		}
		h.logger.Error("get_topup_failed", "user_id", user.ID, "tx_id", txID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"transaction": tx})
}

// HandleSumopodWebhook handles POST /api/v1/webhooks/sumopod.
// Reads raw body BEFORE JSON decoding so Svix HMAC verification matches byte-for-byte.
func (h *Handler) HandleSumopodWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_BODY", "Failed to read webhook body.")
		return
	}

	headers := WebhookHeaders{
		SvixID:        r.Header.Get("svix-id"),
		SvixTimestamp: r.Header.Get("svix-timestamp"),
		SvixSignature: r.Header.Get("svix-signature"),
		WebhookToken:  r.Header.Get("X-Webhook-Token"),
	}

	res, err := h.service.HandleSumopodWebhook(r.Context(), headers, rawBody)
	if err != nil {
		switch {
		case errors.Is(err, ErrWebhookNotConfigured):
			httpx.WriteError(w, http.StatusServiceUnavailable, "WEBHOOK_NOT_CONFIGURED", "Webhook verification secret is not configured.")
		case errors.Is(err, ErrInvalidWebhookAuth):
			h.logger.Warn("sumopod_webhook_auth_rejected", "svix_id", headers.SvixID)
			httpx.WriteError(w, http.StatusUnauthorized, "INVALID_WEBHOOK_SIGNATURE", "Invalid webhook signature or token.")
		default:
			h.logger.Error("sumopod_webhook_error", "svix_id", headers.SvixID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "WEBHOOK_PROCESSING_ERROR", "Failed to process webhook.")
		}
		return
	}

	h.logger.Info("sumopod_webhook_handled",
		"svix_id", headers.SvixID,
		"status", res.Status,
		"order_id", res.OrderID,
		"credited", res.Credited,
	)
	httpx.WriteJSON(w, http.StatusOK, res)
}
