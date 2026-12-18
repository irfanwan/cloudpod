package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/config"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

type stubAuthRepo struct {
	usersByEmail map[string]auth.User
	usersByID    map[uuid.UUID]auth.User
	sessions     map[string]auth.Session
}

func newStubAuthRepo() *stubAuthRepo {
	return &stubAuthRepo{
		usersByEmail: make(map[string]auth.User),
		usersByID:    make(map[uuid.UUID]auth.User),
		sessions:     make(map[string]auth.Session),
	}
}

func (s *stubAuthRepo) CreateUser(_ context.Context, name, email, passwordHash, role string) (auth.User, error) {
	if _, exists := s.usersByEmail[email]; exists {
		return auth.User{}, auth.ErrEmailExists
	}
	u := auth.User{ID: uuid.New(), Name: name, Email: email, PasswordHash: passwordHash, Role: role, IsActive: true, CreatedAt: time.Now().UTC()}
	s.usersByEmail[email] = u
	s.usersByID[u.ID] = u
	return u, nil
}

func (s *stubAuthRepo) FindUserByEmail(_ context.Context, email string) (auth.User, error) {
	u, ok := s.usersByEmail[email]
	if !ok {
		return auth.User{}, auth.ErrInvalidCredentials
	}
	return u, nil
}

func (s *stubAuthRepo) CreateSession(_ context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (auth.Session, error) {
	sess := auth.Session{ID: uuid.New(), UserID: userID, TokenHash: tokenHash, ExpiresAt: expiresAt}
	s.sessions[tokenHash] = sess
	return sess, nil
}

func (s *stubAuthRepo) FindActiveUserBySessionHash(_ context.Context, tokenHash string, now time.Time) (auth.User, error) {
	sess, ok := s.sessions[tokenHash]
	if !ok || sess.RevokedAt != nil || !sess.ExpiresAt.After(now) {
		return auth.User{}, auth.ErrInvalidSession
	}
	return s.usersByID[sess.UserID], nil
}

func (s *stubAuthRepo) RevokeSessionByHash(_ context.Context, tokenHash string, now time.Time) error {
	if sess, ok := s.sessions[tokenHash]; ok {
		t := now
		sess.RevokedAt = &t
		s.sessions[tokenHash] = sess
	}
	return nil
}

func (s *stubAuthRepo) FindOrCreateUserByEmail(_ context.Context, name, email string, _ *string) (auth.User, bool, error) {
	if u, ok := s.usersByEmail[email]; ok {
		return u, false, nil
	}
	u := auth.User{ID: uuid.New(), Name: name, Email: email, Role: "user", IsActive: true, CreatedAt: time.Now().UTC()}
	s.usersByEmail[email] = u
	s.usersByID[u.ID] = u
	return u, true, nil
}

func (s *stubAuthRepo) CreateEmailOTP(_ context.Context, _, _ string, _ time.Time) error { return nil }
func (s *stubAuthRepo) FindLatestActiveOTP(_ context.Context, _ string, _ time.Time) (auth.OTPCode, error) {
	return auth.OTPCode{}, auth.ErrInvalidOTP
}
func (s *stubAuthRepo) IncrementOTPAttempts(_ context.Context, _ uuid.UUID) error    { return nil }
func (s *stubAuthRepo) ConsumeOTP(_ context.Context, _ uuid.UUID, _ time.Time) error { return nil }

func testLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func testConfig() config.Config {
	return config.Config{
		AppEnv:         "test",
		HTTPPort:       "8080",
		FrontendOrigin: "http://localhost:5173",
		DatabaseURL:    "postgres://app:app_password@localhost:5432/clouddeck?sslmode=disable",
	}
}

func TestHealthEndpoint(t *testing.T) {
	router := NewRouter(testConfig(), testLogger(), Dependencies{DB: stubPinger{}})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("expected CORS header %q, got %q", "http://localhost:5173", got)
	}

	var body HealthResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
	if body.Status != "ok" || body.Service != "clouddeck-api" {
		t.Errorf("unexpected health response: %+v", body)
	}
}

func TestReadyEndpoint(t *testing.T) {
	t.Run("returns 200 when postgres ping succeeds", func(t *testing.T) {
		router := NewRouter(testConfig(), testLogger(), Dependencies{DB: stubPinger{err: nil}})

		req := httptest.NewRequest(http.MethodGet, "/ready", nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
		}

		var body ReadyResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode JSON: %v", err)
		}
		if body.Status != "ready" || body.Checks["postgres"] != "ok" {
			t.Errorf("unexpected ready response: %+v", body)
		}
	})

	t.Run("returns 503 when postgres ping fails without leaking error details", func(t *testing.T) {
		router := NewRouter(testConfig(), testLogger(), Dependencies{
			DB: stubPinger{err: errors.New("dial tcp 127.0.0.1:5432: connection refused")},
		})

		req := httptest.NewRequest(http.MethodGet, "/ready", nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, rec.Code)
		}

		var body ReadyResponse
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode JSON: %v", err)
		}
		if body.Status != "not_ready" || body.Checks["postgres"] != "unavailable" {
			t.Errorf("unexpected ready response: %+v", body)
		}
	})
}

func TestAuthRoutesEndToEnd(t *testing.T) {
	authSvc := auth.NewService(newStubAuthRepo())
	router := NewRouter(testConfig(), testLogger(), Dependencies{
		DB:          stubPinger{},
		AuthService: authSvc,
	})

	// 1. /api/v1/me without cookie returns 401.
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /me, got %d", meRec.Code)
	}

	// 2. Register sets an HttpOnly session cookie.
	regBody := `{"name":"Irfan","email":"irfan@example.com","password":"password123"}`
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(regBody))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, regReq)

	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d: %s", regRec.Code, regRec.Body.String())
	}

	var sessionCookie *http.Cookie
	for _, c := range regRec.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || !sessionCookie.HttpOnly {
		t.Fatal("expected HttpOnly session cookie to be set on register")
	}

	// 3. /api/v1/me with cookie succeeds and does not expose password_hash.
	authedMeReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	authedMeReq.AddCookie(sessionCookie)
	authedMeRec := httptest.NewRecorder()
	router.ServeHTTP(authedMeRec, authedMeReq)

	if authedMeRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for authenticated /me, got %d", authedMeRec.Code)
	}
	if strings.Contains(authedMeRec.Body.String(), "password_hash") {
		t.Fatal("/api/v1/me response must never contain password_hash")
	}

	// 4. Logout revokes session so /api/v1/me returns 401 again.
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.AddCookie(sessionCookie)
	logoutRec := httptest.NewRecorder()
	router.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", logoutRec.Code)
	}

	afterLogoutReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	afterLogoutReq.AddCookie(sessionCookie)
	afterLogoutRec := httptest.NewRecorder()
	router.ServeHTTP(afterLogoutRec, afterLogoutReq)
	if afterLogoutRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", afterLogoutRec.Code)
	}
}

func TestCORSRejectsUntrustedOrigin(t *testing.T) {
	router := NewRouter(testConfig(), testLogger(), Dependencies{DB: stubPinger{}})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected empty CORS header for untrusted origin, got %q", got)
	}
}
