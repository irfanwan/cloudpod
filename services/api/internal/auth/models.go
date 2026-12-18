package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	SessionCookieName = "clouddeck_session"
	DefaultSessionTTL = 24 * time.Hour
	DefaultOTPTTL     = 10 * time.Minute
	MaxOTPAttempts    = 5
)

var (
	ErrEmailExists        = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidSession     = errors.New("invalid or expired session")
	ErrAccountDisabled    = errors.New("account has been deactivated")
	ErrInvalidOTP         = errors.New("invalid or expired verification code")
	ErrOTPTooManyAttempts = errors.New("too many invalid attempts, please request a new code")
	ErrTurnstileFailed    = errors.New("security verification failed, please try again")
	ErrValidation         = errors.New("validation failed")
)

// ValidationError carries a safe client-facing message for invalid input.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}

func (e ValidationError) Unwrap() error {
	return ErrValidation
}

// User represents a row in the users table. PasswordHash is never serialized to JSON.
type User struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Session represents a row in the user_sessions table.
type Session struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

// RegisterInput is the payload for POST /api/v1/auth/register.
type RegisterInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginInput is the payload for POST /api/v1/auth/login.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthResult contains the authenticated user and newly issued session token.
type AuthResult struct {
	User      User
	RawToken  string
	ExpiresAt time.Time
}

// OTPCode represents a hashed one-time email verification code.
type OTPCode struct {
	ID         uuid.UUID
	Email      string
	CodeHash   string
	Attempts   int
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedAt  time.Time
}

// RequestOTPInput is the payload for POST /api/v1/auth/otp/request.
type RequestOTPInput struct {
	Email          string `json:"email"`
	TurnstileToken string `json:"turnstile_token,omitempty"`
}

// RequestOTPResult is returned by POST /api/v1/auth/otp/request.
type RequestOTPResult struct {
	Status           string `json:"status"`
	Delivery         string `json:"delivery"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
}

// VerifyOTPInput is the payload for POST /api/v1/auth/otp/verify.
type VerifyOTPInput struct {
	Email string `json:"email"`
	Code  string `json:"code"`
	Name  string `json:"name,omitempty"`
}
