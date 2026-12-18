package marketplace

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/httpx"
)

const maxAIBodyBytes = 32 * 1024

// Handler serves AI catalog and usage endpoints.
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

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.service.ListProducts(r.Context())
	if err != nil {
		h.logger.Error("list_ai_products_failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"products":    products,
		"integration": h.service.IntegrationMode(),
	})
}

func (h *Handler) ExecuteUsage(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAIBodyBytes)
	var input ExecuteUsageInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.ExecuteUsage(r.Context(), user.ID, input)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidPrompt):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_PROMPT", err.Error())
		case errors.Is(err, ErrProductNotFound):
			httpx.WriteError(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "AI product not found or inactive.")
		case errors.Is(err, ErrInsufficientBalance):
			httpx.WriteError(w, http.StatusPaymentRequired, "INSUFFICIENT_BALANCE", "Insufficient wallet balance. Please top up first.")
		case errors.Is(err, ErrProviderFailed):
			h.logger.Error("ai_provider_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusBadGateway, "AI_PROVIDER_ERROR", "AI provider failed to generate a response. No balance was deducted.")
		default:
			h.logger.Error("ai_usage_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ListUsages(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	usages, err := h.service.ListUsages(r.Context(), user.ID, 20)
	if err != nil {
		h.logger.Error("list_ai_usages_failed", "user_id", user.ID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"usages": usages})
}

func (h *Handler) ListChatSessions(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	sessions, err := h.service.ListChatSessions(r.Context(), user.ID)
	if err != nil {
		h.logger.Error("list_chat_sessions_failed", "user_id", user.ID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (h *Handler) GetChatSession(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "Chat session ID must be a valid UUID.")
		return
	}

	session, messages, err := h.service.GetChatSession(r.Context(), user.ID, sessionID)
	if err != nil {
		if errors.Is(err, ErrChatSessionNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "CHAT_SESSION_NOT_FOUND", "Chat session not found.")
			return
		}
		h.logger.Error("get_chat_session_failed", "user_id", user.ID, "session_id", sessionID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"session":  session,
		"messages": messages,
	})
}

func (h *Handler) SendChatMessage(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAIBodyBytes)
	var input SendChatMessageInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.SendChatMessage(r.Context(), user.ID, input)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidPrompt):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_PROMPT", err.Error())
		case errors.Is(err, ErrProductNotFound):
			httpx.WriteError(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "AI model not found or inactive.")
		case errors.Is(err, ErrChatSessionNotFound):
			httpx.WriteError(w, http.StatusNotFound, "CHAT_SESSION_NOT_FOUND", "Chat session not found.")
		case errors.Is(err, ErrInsufficientBalance):
			httpx.WriteError(w, http.StatusPaymentRequired, "INSUFFICIENT_BALANCE", "Insufficient wallet balance. Please top up first.")
		case errors.Is(err, ErrProviderFailed):
			h.logger.Error("ai_chat_provider_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusBadGateway, "AI_PROVIDER_ERROR", "AI provider failed to respond. No balance was deducted.")
		default:
			h.logger.Error("ai_chat_send_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) DeleteChatSession(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "Chat session ID must be a valid UUID.")
		return
	}

	if err := h.service.DeleteChatSession(r.Context(), user.ID, sessionID); err != nil {
		if errors.Is(err, ErrChatSessionNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "CHAT_SESSION_NOT_FOUND", "Chat session not found.")
			return
		}
		h.logger.Error("delete_chat_session_failed", "user_id", user.ID, "session_id", sessionID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *Handler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	keys, err := h.service.ListAPIKeys(r.Context(), user.ID)
	if err != nil {
		h.logger.Error("list_ai_api_keys_failed", "user_id", user.ID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"api_keys": keys})
}

func (h *Handler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAIBodyBytes)
	var input CreateAPIKeyInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.CreateAPIKey(r.Context(), user.ID, input)
	if err != nil {
		if errors.Is(err, ErrInvalidKeyName) {
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_KEY_NAME", err.Error())
			return
		}
		h.logger.Error("create_ai_api_key_failed", "user_id", user.ID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) DeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	keyID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "API key ID must be a valid UUID.")
		return
	}

	if err := h.service.DeleteAPIKey(r.Context(), user.ID, keyID); err != nil {
		if errors.Is(err, ErrAPIKeyNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "API_KEY_NOT_FOUND", "API key not found.")
			return
		}
		h.logger.Error("delete_ai_api_key_failed", "user_id", user.ID, "key_id", keyID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (h *Handler) ExecuteExternalAPI(w http.ResponseWriter, r *http.Request) {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		httpx.WriteError(w, http.StatusUnauthorized, "MISSING_API_KEY", "Authorization header with Bearer API key is required.")
		return
	}
	rawKey := strings.TrimSpace(authHeader[7:])

	r.Body = http.MaxBytesReader(w, r.Body, maxAIBodyBytes)
	var input ExecuteUsageInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.ExecuteExternalAPI(r.Context(), rawKey, input)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAPIKey):
			httpx.WriteError(w, http.StatusUnauthorized, "INVALID_API_KEY", "Invalid or revoked API key.")
		case errors.Is(err, ErrInvalidPrompt):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_PROMPT", err.Error())
		case errors.Is(err, ErrProductNotFound):
			httpx.WriteError(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "AI model not found or inactive.")
		case errors.Is(err, ErrInsufficientBalance):
			httpx.WriteError(w, http.StatusPaymentRequired, "INSUFFICIENT_BALANCE", "Insufficient wallet balance. Please top up first.")
		case errors.Is(err, ErrProviderFailed):
			h.logger.Error("ai_external_provider_failed", "error", err)
			httpx.WriteError(w, http.StatusBadGateway, "AI_PROVIDER_ERROR", "AI provider failed to respond. No balance was deducted.")
		default:
			h.logger.Error("ai_external_api_failed", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, res)
}
