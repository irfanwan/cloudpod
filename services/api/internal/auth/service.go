package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Service encapsulates authentication business logic (Password, Email OTP, and Google OAuth).
type Service struct {
	repo        Repository
	mailer      Mailer
	googleOAuth *GoogleOAuthClient
	turnstile   *TurnstileVerifier
	adminEmail  string
	sessionTTL  time.Duration
	otpTTL      time.Duration
	bcryptCost  int
	nowFn       func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{
		repo:       repo,
		sessionTTL: DefaultSessionTTL,
		otpTTL:     DefaultOTPTTL,
		bcryptCost: bcrypt.DefaultCost,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) SetMailer(m Mailer) {
	s.mailer = m
}

func (s *Service) SetGoogleOAuth(g *GoogleOAuthClient) {
	s.googleOAuth = g
}

func (s *Service) SetTurnstile(v *TurnstileVerifier) {
	s.turnstile = v
}

func (s *Service) SetAdminEmail(email string) {
	s.adminEmail = normalizeEmail(email)
}

func (s *Service) notifyAdminNewUser(user User, method string) {
	if s.mailer == nil || s.adminEmail == "" || strings.EqualFold(user.Email, s.adminEmail) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = s.mailer.SendNewUserAlert(ctx, s.adminEmail, user.Name, user.Email, method)
	}()
}

func (s *Service) TurnstileSiteKey() string {
	if s.turnstile == nil {
		return ""
	}
	return s.turnstile.SiteKey()
}

func (s *Service) GoogleEnabled() bool {
	return s.googleOAuth != nil && s.googleOAuth.Enabled()
}

func (s *Service) MailerDeliveryMode() string {
	if s.mailer == nil {
		return "dev_log"
	}
	return s.mailer.DeliveryMode()
}

func (s *Service) Register(ctx context.Context, input RegisterInput) (AuthResult, error) {
	name := strings.TrimSpace(input.Name)
	email := normalizeEmail(input.Email)
	password := input.Password

	if len(name) < 2 || len(name) > 120 {
		return AuthResult{}, ValidationError{Message: "Name must be between 2 and 120 characters."}
	}
	if err := validateEmail(email); err != nil {
		return AuthResult{}, err
	}
	if err := validatePassword(password); err != nil {
		return AuthResult{}, err
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(password), s.bcryptCost)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.repo.CreateUser(ctx, name, email, string(hashBytes), "user")
	if err != nil {
		return AuthResult{}, err
	}
	s.notifyAdminNewUser(user, "Password")

	return s.issueSession(ctx, user)
}

func (s *Service) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	email := normalizeEmail(input.Email)
	if email == "" || input.Password == "" {
		return AuthResult{}, ValidationError{Message: "Email and password are required."}
	}

	user, err := s.repo.FindUserByEmail(ctx, email)
	if err != nil || user.PasswordHash == "" {
		return AuthResult{}, ErrInvalidCredentials
	}
	if !user.IsActive {
		return AuthResult{}, ErrAccountDisabled
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}

	return s.issueSession(ctx, user)
}

// RequestEmailOTP generates a 6-digit verification code, stores its SHA-256 hash, and sends it via Mailer.
func (s *Service) RequestEmailOTP(ctx context.Context, input RequestOTPInput) (RequestOTPResult, error) {
	email := normalizeEmail(input.Email)
	if err := validateEmail(email); err != nil {
		return RequestOTPResult{}, err
	}
	if s.turnstile != nil && s.turnstile.Enabled() {
		if err := s.turnstile.Verify(ctx, input.TurnstileToken, ""); err != nil {
			return RequestOTPResult{}, err
		}
	}

	code, err := generateSixDigitOTP()
	if err != nil {
		return RequestOTPResult{}, fmt.Errorf("generate otp: %w", err)
	}

	expiresAt := s.nowFn().Add(s.otpTTL)
	if err := s.repo.CreateEmailOTP(ctx, email, hashOTP(email, code), expiresAt); err != nil {
		return RequestOTPResult{}, err
	}

	delivery := "dev_log"
	if s.mailer != nil {
		delivery = s.mailer.DeliveryMode()
		if err := s.mailer.SendOTP(ctx, email, code); err != nil {
			return RequestOTPResult{}, err
		}
	}

	return RequestOTPResult{
		Status:           "sent",
		Delivery:         delivery,
		ExpiresInSeconds: int(s.otpTTL.Seconds()),
	}, nil
}

// VerifyEmailOTP verifies the 6-digit code, finds or creates the user + wallet, and issues a session.
func (s *Service) VerifyEmailOTP(ctx context.Context, input VerifyOTPInput) (AuthResult, error) {
	email := normalizeEmail(input.Email)
	code := strings.TrimSpace(input.Code)

	if err := validateEmail(email); err != nil {
		return AuthResult{}, err
	}
	if len(code) != 6 {
		return AuthResult{}, ValidationError{Message: "Verification code must be 6 digits."}
	}

	now := s.nowFn()
	record, err := s.repo.FindLatestActiveOTP(ctx, email, now)
	if err != nil {
		return AuthResult{}, ErrInvalidOTP
	}
	if record.Attempts >= MaxOTPAttempts {
		return AuthResult{}, ErrOTPTooManyAttempts
	}

	expectedHash := hashOTP(email, code)
	if subtle.ConstantTimeCompare([]byte(record.CodeHash), []byte(expectedHash)) != 1 {
		_ = s.repo.IncrementOTPAttempts(ctx, record.ID)
		return AuthResult{}, ErrInvalidOTP
	}

	if err := s.repo.ConsumeOTP(ctx, record.ID, now); err != nil {
		return AuthResult{}, err
	}

	displayName := deriveDisplayName(input.Name, email)
	user, isNew, err := s.repo.FindOrCreateUserByEmail(ctx, displayName, email, nil)
	if err != nil {
		return AuthResult{}, err
	}
	if isNew {
		s.notifyAdminNewUser(user, "Email OTP")
	}
	if !user.IsActive {
		return AuthResult{}, ErrAccountDisabled
	}

	return s.issueSession(ctx, user)
}

func (s *Service) StartGoogleOAuth() (authURL string, state string, err error) {
	if !s.GoogleEnabled() {
		return "", "", ErrOAuthNotConfigured
	}
	state, err = generateRandomToken(24)
	if err != nil {
		return "", "", fmt.Errorf("generate oauth state: %w", err)
	}
	return s.googleOAuth.AuthURL(state), state, nil
}

func (s *Service) CompleteGoogleOAuth(ctx context.Context, code string) (AuthResult, error) {
	if !s.GoogleEnabled() {
		return AuthResult{}, ErrOAuthNotConfigured
	}
	profile, err := s.googleOAuth.ExchangeAndFetchProfile(ctx, code)
	if err != nil {
		return AuthResult{}, err
	}

	email := normalizeEmail(profile.Email)
	displayName := deriveDisplayName(profile.Name, email)
	googleID := profile.Sub

	user, isNew, err := s.repo.FindOrCreateUserByEmail(ctx, displayName, email, &googleID)
	if err != nil {
		return AuthResult{}, err
	}
	if isNew {
		s.notifyAdminNewUser(user, "Google")
	}
	if !user.IsActive {
		return AuthResult{}, ErrAccountDisabled
	}
	return s.issueSession(ctx, user)
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	return s.repo.RevokeSessionByHash(ctx, hashToken(rawToken), s.nowFn())
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (User, error) {
	if strings.TrimSpace(rawToken) == "" {
		return User{}, ErrInvalidSession
	}
	return s.repo.FindActiveUserBySessionHash(ctx, hashToken(rawToken), s.nowFn())
}

func (s *Service) issueSession(ctx context.Context, user User) (AuthResult, error) {
	rawToken, err := generateRandomToken(32)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate session token: %w", err)
	}

	expiresAt := s.nowFn().Add(s.sessionTTL)
	if _, err := s.repo.CreateSession(ctx, user.ID, hashToken(rawToken), expiresAt); err != nil {
		return AuthResult{}, err
	}

	return AuthResult{
		User:      user,
		RawToken:  rawToken,
		ExpiresAt: expiresAt,
	}, nil
}

func deriveDisplayName(provided, email string) string {
	name := strings.TrimSpace(provided)
	if len(name) >= 2 && len(name) <= 120 {
		return name
	}
	if at := strings.Index(email, "@"); at > 0 {
		prefix := strings.ReplaceAll(email[:at], ".", " ")
		prefix = strings.ReplaceAll(prefix, "_", " ")
		prefix = strings.TrimSpace(prefix)
		if len(prefix) >= 2 {
			return prefix
		}
	}
	return "CloudPod User"
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateEmail(email string) error {
	if email == "" || len(email) > 255 {
		return ValidationError{Message: "A valid email address is required."}
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, ".") {
		return ValidationError{Message: "Email format is invalid."}
	}
	return nil
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return ValidationError{Message: "Password must be at least 8 characters."}
	}
	if len([]byte(password)) > 72 {
		return ValidationError{Message: "Password must not exceed 72 bytes."}
	}
	return nil
}

func generateRandomToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func generateSixDigitOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func hashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func hashOTP(email, code string) string {
	sum := sha256.Sum256([]byte(email + ":" + code))
	return hex.EncodeToString(sum[:])
}
