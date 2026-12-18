package wallet

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/httpx"
)

// Handler serves authenticated wallet read endpoints.
// Note: Credits/debits are NEVER exposed as arbitrary client buttons; they happen via verified backend flows.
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

func (h *Handler) GetWallet(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	wlt, err := h.service.GetWallet(r.Context(), user.ID)
	if err != nil {
		if errors.Is(err, ErrWalletNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "WALLET_NOT_FOUND", "Wallet not found.")
			return
		}
		h.logger.Error("get_wallet_failed", "user_id", user.ID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]Wallet{"wallet": wlt})
}

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	limit := parseIntQuery(r, "limit", defaultListLimit)
	offset := parseIntQuery(r, "offset", 0)

	txs, appliedLimit, appliedOffset, err := h.service.ListTransactions(r.Context(), user.ID, limit, offset)
	if err != nil {
		h.logger.Error("list_wallet_transactions_failed", "user_id", user.ID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"transactions": txs,
		"limit":        appliedLimit,
		"offset":       appliedOffset,
	})
}

func parseIntQuery(r *http.Request, key string, fallback int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}
