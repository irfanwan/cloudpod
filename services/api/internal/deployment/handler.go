package deployment

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/httpx"
)

const maxDeployBodyBytes = 16 * 1024

// Handler serves container template allowlist and deployment lifecycle endpoints.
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

func (h *Handler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	templates, err := h.service.ListTemplates(r.Context())
	if err != nil {
		h.logger.Error("list_deployment_templates_failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"templates": templates,
		"plans":     h.service.ListPlans(),
		"regions":   h.service.ListRegions(),
	})
}

func (h *Handler) CreateDeployment(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxDeployBodyBytes)
	var input CreateDeploymentInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	dep, err := h.service.CreateDeployment(r.Context(), user.ID, input)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidName):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_NAME", err.Error())
		case errors.Is(err, ErrTemplateNotFound):
			httpx.WriteError(w, http.StatusBadRequest, "TEMPLATE_NOT_ALLOWED", "Requested template is not in the active allowlist.")
		case errors.Is(err, ErrTemplateComingSoon):
			httpx.WriteError(w, http.StatusBadRequest, "TEMPLATE_COMING_SOON", err.Error())
		case errors.Is(err, ErrInvalidPlan):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_PLAN", err.Error())
		case errors.Is(err, ErrInvalidRegion):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_REGION", err.Error())
		case errors.Is(err, ErrInvalidBillingCycle):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_BILLING_CYCLE", err.Error())
		case errors.Is(err, ErrInsufficientBalance):
			httpx.WriteError(w, http.StatusPaymentRequired, "INSUFFICIENT_BALANCE", "Insufficient wallet balance. Please top up your wallet first.")
		case errors.Is(err, ErrQuotaExceeded):
			httpx.WriteError(w, http.StatusConflict, "QUOTA_EXCEEDED", err.Error())
		case errors.Is(err, ErrRuntimeUnavailable):
			httpx.WriteError(w, http.StatusServiceUnavailable, "RUNTIME_UNAVAILABLE", "Docker runtime is currently unavailable.")
		case errors.Is(err, ErrRuntimeFailed):
			h.logger.Error("deployment_runtime_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusBadGateway, "RUNTIME_ERROR", "Failed to start container from template.")
		default:
			h.logger.Error("create_deployment_failed", "user_id", user.ID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"deployment": dep})
}

func (h *Handler) ListDeployments(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	list, err := h.service.ListDeployments(r.Context(), user.ID)
	if err != nil {
		h.logger.Error("list_deployments_failed", "user_id", user.ID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deployments": list})
}

func (h *Handler) GetDeployment(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	depID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "Deployment ID must be a valid UUID.")
		return
	}

	dep, err := h.service.GetDeployment(r.Context(), user.ID, depID)
	if err != nil {
		if errors.Is(err, ErrDeploymentNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "DEPLOYMENT_NOT_FOUND", "Deployment not found.")
			return
		}
		h.logger.Error("get_deployment_failed", "user_id", user.ID, "deployment_id", depID, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deployment": dep})
}

func (h *Handler) StopDeployment(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	depID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "Deployment ID must be a valid UUID.")
		return
	}

	dep, err := h.service.StopDeployment(r.Context(), user.ID, depID)
	if err != nil {
		switch {
		case errors.Is(err, ErrDeploymentNotFound):
			httpx.WriteError(w, http.StatusNotFound, "DEPLOYMENT_NOT_FOUND", "Deployment not found.")
		case errors.Is(err, ErrRuntimeFailed):
			h.logger.Error("stop_deployment_runtime_failed", "user_id", user.ID, "deployment_id", depID, "error", err)
			httpx.WriteError(w, http.StatusBadGateway, "RUNTIME_ERROR", "Failed to stop container.")
		default:
			h.logger.Error("stop_deployment_failed", "user_id", user.ID, "deployment_id", depID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deployment": dep})
}

func (h *Handler) StartDeployment(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	depID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "Deployment ID must be a valid UUID.")
		return
	}

	dep, err := h.service.StartDeployment(r.Context(), user.ID, depID)
	if err != nil {
		switch {
		case errors.Is(err, ErrDeploymentNotFound):
			httpx.WriteError(w, http.StatusNotFound, "DEPLOYMENT_NOT_FOUND", "Deployment not found.")
		case errors.Is(err, ErrDeploymentNotStopped):
			httpx.WriteError(w, http.StatusConflict, "DEPLOYMENT_NOT_STOPPED", err.Error())
		case errors.Is(err, ErrDeploymentExpired):
			httpx.WriteError(w, http.StatusPaymentRequired, "DEPLOYMENT_EXPIRED", err.Error())
		case errors.Is(err, ErrQuotaExceeded):
			httpx.WriteError(w, http.StatusConflict, "QUOTA_EXCEEDED", err.Error())
		case errors.Is(err, ErrRuntimeUnavailable):
			httpx.WriteError(w, http.StatusServiceUnavailable, "RUNTIME_UNAVAILABLE", "Docker runtime is currently unavailable.")
		case errors.Is(err, ErrRuntimeFailed):
			h.logger.Error("start_deployment_runtime_failed", "user_id", user.ID, "deployment_id", depID, "error", err)
			httpx.WriteError(w, http.StatusBadGateway, "RUNTIME_ERROR", "Failed to start container.")
		default:
			h.logger.Error("start_deployment_failed", "user_id", user.ID, "deployment_id", depID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deployment": dep})
}

func (h *Handler) DeleteDeployment(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	depID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "Deployment ID must be a valid UUID.")
		return
	}

	if err := h.service.DeleteDeployment(r.Context(), user.ID, depID); err != nil {
		switch {
		case errors.Is(err, ErrDeploymentNotFound):
			httpx.WriteError(w, http.StatusNotFound, "DEPLOYMENT_NOT_FOUND", "Deployment not found.")
		case errors.Is(err, ErrDeploymentActive):
			httpx.WriteError(w, http.StatusConflict, "DEPLOYMENT_ACTIVE", err.Error())
		default:
			h.logger.Error("delete_deployment_failed", "user_id", user.ID, "deployment_id", depID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
