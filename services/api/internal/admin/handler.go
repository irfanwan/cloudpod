package admin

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

// Handler serves admin-only user management endpoints.
// Must be mounted behind auth.RequireAuth + auth.RequireRole("admin").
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

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	ov, err := h.service.GetOverview(r.Context())
	if err != nil {
		h.logger.Error("admin_overview_failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ov)
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.service.ListUsers(r.Context())
	if err != nil {
		h.logger.Error("admin_list_users_failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *Handler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.")
		return
	}

	var body struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	updated, err := h.service.UpdateUserRole(r.Context(), actor.ID, targetID, body.Role)
	if err != nil {
		switch {
		case errors.Is(err, ErrCannotModifySelf):
			httpx.WriteError(w, http.StatusBadRequest, "CANNOT_MODIFY_SELF", err.Error())
		case errors.Is(err, ErrInvalidRole):
			httpx.WriteError(w, http.StatusBadRequest, "INVALID_ROLE", err.Error())
		case errors.Is(err, ErrUserNotFound):
			httpx.WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found.")
		default:
			h.logger.Error("admin_update_role_failed", "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (h *Handler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.")
		return
	}

	var body struct {
		IsActive bool `json:"is_active"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	updated, err := h.service.UpdateUserStatus(r.Context(), actor.ID, targetID, body.IsActive)
	if err != nil {
		switch {
		case errors.Is(err, ErrCannotModifySelf):
			httpx.WriteError(w, http.StatusBadRequest, "CANNOT_MODIFY_SELF", err.Error())
		case errors.Is(err, ErrUserNotFound):
			httpx.WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found.")
		default:
			h.logger.Error("admin_update_status_failed", "target_id", targetID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.")
		return
	}

	if err := h.service.DeleteUser(r.Context(), actor.ID, targetID); err != nil {
		switch {
		case errors.Is(err, ErrCannotModifySelf):
			httpx.WriteError(w, http.StatusBadRequest, "CANNOT_DELETE_SELF", err.Error())
		case errors.Is(err, ErrUserNotFound):
			httpx.WriteError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found.")
		default:
			h.logger.Error("admin_delete_user_failed", "target_id", targetID, "error", err)
			httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
		}
		return
	}

	h.logger.Info("admin_deleted_user", "admin_id", actor.ID, "deleted_user_id", targetID)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
