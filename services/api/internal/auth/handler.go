package auth

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"clouddeck/api/internal/httpx"
)

const maxAuthBodyBytes = 16 * 1024 // 16 KB

// Handler serves HTTP endpoints for authentication (Email OTP, Google OAuth, and Password).
type Handler struct {
	service        *Service
	logger         *slog.Logger
	secureCookie   bool
	frontendOrigin string
}

func NewHandler(service *Service, logger *slog.Logger, secureCookie bool, frontendOrigin string) *Handler {
	return &Handler{
		service:        service,
		logger:         logger,
		secureCookie:   secureCookie,
		frontendOrigin: strings.TrimRight(frontendOrigin, "/"),
	}
}

type userResponse struct {
	User User `json:"user"`
}

func (h *Handler) Providers(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"otp":                true,
		"otp_delivery":       h.service.MailerDeliveryMode(),
		"google":             h.service.GoogleEnabled(),
		"turnstile_site_key": h.service.TurnstileSiteKey(),
	})
}

func (h *Handler) RequestOTP(w http.ResponseWriter, r *http.Request) {
	var input RequestOTPInput
	if err := decodeJSON(w, r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.RequestEmailOTP(r.Context(), input)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var input VerifyOTPInput
	if err := decodeJSON(w, r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.VerifyEmailOTP(r.Context(), input)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}

	h.setSessionCookie(w, res.RawToken, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, userResponse{User: res.User})
}

func (h *Handler) GoogleStart(w http.ResponseWriter, r *http.Request) {
	authURL, state, err := h.service.StartGoogleOAuth()
	if err != nil {
		if errors.Is(err, ErrOAuthNotConfigured) {
			httpx.WriteError(w, http.StatusServiceUnavailable, "GOOGLE_NOT_CONFIGURED", "Google Sign-In is not configured on the server.")
			return
		}
		h.logger.Error("google_oauth_start_failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to start Google Sign-In.")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    state,
		Path:     "/",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *Handler) GoogleCallback(w http.ResponseWriter, r *http.Request) {
	stateParam := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")

	stateCookie, err := r.Cookie(OAuthStateCookieName)
	http.SetCookie(w, &http.Cookie{
		Name:     OAuthStateCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})

	if err != nil || stateParam == "" || code == "" ||
		subtle.ConstantTimeCompare([]byte(stateCookie.Value), []byte(stateParam)) != 1 {
		http.Redirect(w, r, h.frontendOrigin+"/?auth_error=google_state_invalid", http.StatusFound)
		return
	}

	res, err := h.service.CompleteGoogleOAuth(r.Context(), code)
	if err != nil {
		h.logger.Error("google_oauth_callback_failed", "error", err)
		http.Redirect(w, r, h.frontendOrigin+"/?auth_error=google_login_failed", http.StatusFound)
		return
	}

	h.setSessionCookie(w, res.RawToken, res.ExpiresAt)
	http.Redirect(w, r, h.frontendOrigin+"/", http.StatusFound)
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var input RegisterInput
	if err := decodeJSON(w, r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.Register(r.Context(), input)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}

	h.setSessionCookie(w, res.RawToken, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusCreated, userResponse{User: res.User})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var input LoginInput
	if err := decodeJSON(w, r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "Request body must be valid JSON.")
		return
	}

	res, err := h.service.Login(r.Context(), input)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}

	h.setSessionCookie(w, res.RawToken, res.ExpiresAt)
	httpx.WriteJSON(w, http.StatusOK, userResponse{User: res.User})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		if err := h.service.Logout(r.Context(), cookie.Value); err != nil {
			h.logger.Error("logout_revoke_failed", "error", err)
		}
	}

	h.clearSessionCookie(w)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication is required.")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, userResponse{User: user})
}

func (h *Handler) handleAuthError(w http.ResponseWriter, err error) {
	var valErr ValidationError
	switch {
	case errors.As(err, &valErr):
		httpx.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", valErr.Message)
	case errors.Is(err, ErrEmailExists):
		httpx.WriteError(w, http.StatusConflict, "EMAIL_EXISTS", "An account with this email already exists.")
	case errors.Is(err, ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password.")
	case errors.Is(err, ErrAccountDisabled):
		httpx.WriteError(w, http.StatusForbidden, "ACCOUNT_DISABLED", "Your account has been deactivated. Please contact an administrator.")
	case errors.Is(err, ErrInvalidOTP):
		httpx.WriteError(w, http.StatusUnauthorized, "INVALID_OTP", "Invalid or expired verification code.")
	case errors.Is(err, ErrOTPTooManyAttempts):
		httpx.WriteError(w, http.StatusTooManyRequests, "OTP_TOO_MANY_ATTEMPTS", "Too many invalid attempts. Please request a new code.")
	case errors.Is(err, ErrTurnstileFailed):
		httpx.WriteError(w, http.StatusBadRequest, "TURNSTILE_FAILED", "Security verification failed. Please complete the check and try again.")
	default:
		h.logger.Error("auth_handler_error", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal server error occurred.")
	}
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, rawToken string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAuthBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
