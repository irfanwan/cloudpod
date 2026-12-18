package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type memoryRepo struct {
	usersByEmail map[string]User
	usersByID    map[uuid.UUID]User
	sessions     map[string]Session
	otps         []OTPCode
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{
		usersByEmail: make(map[string]User),
		usersByID:    make(map[uuid.UUID]User),
		sessions:     make(map[string]Session),
	}
}

func (m *memoryRepo) FindOrCreateUserByEmail(_ context.Context, name, email string, _ *string) (User, bool, error) {
	if u, exists := m.usersByEmail[email]; exists {
		return u, false, nil
	}
	now := time.Now().UTC()
	u := User{ID: uuid.New(), Name: name, Email: email, Role: "user", IsActive: true, CreatedAt: now, UpdatedAt: now}
	m.usersByEmail[email] = u
	m.usersByID[u.ID] = u
	return u, true, nil
}

func (m *memoryRepo) CreateEmailOTP(_ context.Context, email, codeHash string, expiresAt time.Time) error {
	m.otps = append(m.otps, OTPCode{
		ID:        uuid.New(),
		Email:     email,
		CodeHash:  codeHash,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now().UTC(),
	})
	return nil
}

func (m *memoryRepo) FindLatestActiveOTP(_ context.Context, email string, now time.Time) (OTPCode, error) {
	for i := len(m.otps) - 1; i >= 0; i-- {
		o := m.otps[i]
		if o.Email == email && o.ConsumedAt == nil && o.ExpiresAt.After(now) {
			return o, nil
		}
	}
	return OTPCode{}, ErrInvalidOTP
}

func (m *memoryRepo) IncrementOTPAttempts(_ context.Context, id uuid.UUID) error {
	for i := range m.otps {
		if m.otps[i].ID == id {
			m.otps[i].Attempts++
		}
	}
	return nil
}

func (m *memoryRepo) ConsumeOTP(_ context.Context, id uuid.UUID, now time.Time) error {
	for i := range m.otps {
		if m.otps[i].ID == id {
			t := now
			m.otps[i].ConsumedAt = &t
		}
	}
	return nil
}

type captureMailer struct {
	lastEmail string
	lastCode  string
}

func (c *captureMailer) DeliveryMode() string { return "email" }
func (c *captureMailer) SendOTP(_ context.Context, toEmail, code string) error {
	c.lastEmail = toEmail
	c.lastCode = code
	return nil
}
func (c *captureMailer) SendNewUserAlert(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (m *memoryRepo) CreateUser(_ context.Context, name, email, passwordHash, role string) (User, error) {
	if _, exists := m.usersByEmail[email]; exists {
		return User{}, ErrEmailExists
	}
	now := time.Now().UTC()
	u := User{
		ID:           uuid.New(),
		Name:         name,
		Email:        email,
		PasswordHash: passwordHash,
		Role:         role,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	m.usersByEmail[email] = u
	m.usersByID[u.ID] = u
	return u, nil
}

func (m *memoryRepo) FindUserByEmail(_ context.Context, email string) (User, error) {
	u, ok := m.usersByEmail[email]
	if !ok {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

func (m *memoryRepo) CreateSession(_ context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (Session, error) {
	s := Session{
		ID:        uuid.New(),
		UserID:    userID,
		TokenHash: tokenHash,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now().UTC(),
	}
	m.sessions[tokenHash] = s
	return s, nil
}

func (m *memoryRepo) FindActiveUserBySessionHash(_ context.Context, tokenHash string, now time.Time) (User, error) {
	s, ok := m.sessions[tokenHash]
	if !ok || s.RevokedAt != nil || !s.ExpiresAt.After(now) {
		return User{}, ErrInvalidSession
	}
	u, ok := m.usersByID[s.UserID]
	if !ok {
		return User{}, ErrInvalidSession
	}
	return u, nil
}

func (m *memoryRepo) RevokeSessionByHash(_ context.Context, tokenHash string, now time.Time) error {
	s, ok := m.sessions[tokenHash]
	if ok && s.RevokedAt == nil {
		t := now
		s.RevokedAt = &t
		m.sessions[tokenHash] = s
	}
	return nil
}

func newTestService() (*Service, *memoryRepo) {
	repo := newMemoryRepo()
	svc := NewService(repo)
	svc.bcryptCost = bcrypt.MinCost
	return svc, repo
}

func TestRegisterLoginLogoutFlow(t *testing.T) {
	svc, repo := newTestService()
	ctx := context.Background()

	// 1. Register succeeds and stores hashed password (never plaintext) + hashed session token.
	regRes, err := svc.Register(ctx, RegisterInput{
		Name:     "Irfan",
		Email:    "Irfan@Example.com",
		Password: "supersecretpassword",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if regRes.User.Email != "irfan@example.com" {
		t.Errorf("expected normalized lowercase email, got %q", regRes.User.Email)
	}
	if regRes.User.PasswordHash == "supersecretpassword" {
		t.Fatal("password must never be stored in plaintext")
	}
	if _, storedRaw := repo.sessions[regRes.RawToken]; storedRaw {
		t.Fatal("raw session token must never be stored directly in repository")
	}

	// 2. Duplicate email is rejected.
	_, err = svc.Register(ctx, RegisterInput{
		Name:     "Duplicate User",
		Email:    "irfan@example.com",
		Password: "anotherpassword",
	})
	if !errors.Is(err, ErrEmailExists) {
		t.Fatalf("expected ErrEmailExists, got %v", err)
	}

	// 3. Authenticate works with valid session token.
	authedUser, err := svc.Authenticate(ctx, regRes.RawToken)
	if err != nil {
		t.Fatalf("authenticate failed: %v", err)
	}
	if authedUser.ID != regRes.User.ID {
		t.Errorf("expected user ID %s, got %s", regRes.User.ID, authedUser.ID)
	}

	// 4. Logout revokes the session immediately.
	if err := svc.Logout(ctx, regRes.RawToken); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	if _, err := svc.Authenticate(ctx, regRes.RawToken); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected ErrInvalidSession after logout, got %v", err)
	}

	// 5. Login with wrong password fails with ErrInvalidCredentials.
	_, err = svc.Login(ctx, LoginInput{
		Email:    "irfan@example.com",
		Password: "wrongpassword",
	})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}

	// 6. Login with correct password issues a new active session.
	loginRes, err := svc.Login(ctx, LoginInput{
		Email:    "irfan@example.com",
		Password: "supersecretpassword",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if loginRes.RawToken == "" || loginRes.RawToken == regRes.RawToken {
		t.Fatal("expected a fresh session token on login")
	}
}

func TestValidationRules(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	cases := []struct {
		name  string
		input RegisterInput
	}{
		{"short name", RegisterInput{Name: "A", Email: "a@example.com", Password: "password123"}},
		{"invalid email", RegisterInput{Name: "Irfan", Email: "not-an-email", Password: "password123"}},
		{"short password", RegisterInput{Name: "Irfan", Email: "a@example.com", Password: "short"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Register(ctx, tc.input)
			if !errors.Is(err, ErrValidation) {
				t.Errorf("expected ErrValidation for %s, got %v", tc.name, err)
			}
		})
	}
}

func TestRequireRoleMiddleware(t *testing.T) {
	protected := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("rejects regular user with 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req = req.WithContext(WithUser(req.Context(), User{ID: uuid.New(), Role: "user"}))
		rec := httptest.NewRecorder()

		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("allows admin user with 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		req = req.WithContext(WithUser(req.Context(), User{ID: uuid.New(), Role: "admin"}))
		rec := httptest.NewRecorder()

		protected.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})
}

func TestEmailOTPFlow(t *testing.T) {
	svc, _ := newTestService()
	mailer := &captureMailer{}
	svc.SetMailer(mailer)
	ctx := context.Background()

	// 1. Request OTP issues a 6-digit code via Mailer.
	reqRes, err := svc.RequestEmailOTP(ctx, RequestOTPInput{Email: "OtpUser@Example.com"})
	if err != nil {
		t.Fatalf("RequestEmailOTP failed: %v", err)
	}
	if reqRes.Status != "sent" || len(mailer.lastCode) != 6 {
		t.Fatalf("expected 6-digit OTP sent, got res=%+v code=%q", reqRes, mailer.lastCode)
	}

	// 2. Wrong OTP fails and increments attempts.
	if _, err := svc.VerifyEmailOTP(ctx, VerifyOTPInput{
		Email: "otpuser@example.com",
		Code:  "000000",
	}); !errors.Is(err, ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP for wrong code, got %v", err)
	}

	// 3. Valid OTP logs in / auto-creates passwordless user and issues session.
	authRes, err := svc.VerifyEmailOTP(ctx, VerifyOTPInput{
		Email: "otpuser@example.com",
		Code:  mailer.lastCode,
		Name:  "OTP User",
	})
	if err != nil {
		t.Fatalf("VerifyEmailOTP failed: %v", err)
	}
	if authRes.User.Email != "otpuser@example.com" || authRes.User.Name != "OTP User" || authRes.RawToken == "" {
		t.Fatalf("unexpected OTP auth result: %+v", authRes)
	}

	// 4. Reusing consumed OTP MUST be rejected.
	if _, err := svc.VerifyEmailOTP(ctx, VerifyOTPInput{
		Email: "otpuser@example.com",
		Code:  mailer.lastCode,
	}); !errors.Is(err, ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP when reusing consumed code, got %v", err)
	}
}
