package config

import (
	"errors"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	AppEnv         string
	HTTPPort       string
	FrontendOrigin string
	AdminEmail     string
	DatabaseURL    string
	RedisAddr      string

	PaymentProvider             string
	SumopodPaymentBaseURL       string
	SumopodPaymentAPIKey        string
	SumopodWebhookSigningSecret string
	SumopodWebhookToken         string

	AIProvider string
	AIAPIKey   string

	SMTPHost string
	SMTPPort string
	SMTPUser string
	SMTPPass string
	SMTPFrom string

	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string

	TurnstileSiteKey   string
	TurnstileSecretKey string

	DeploymentPublicHost string
	DeploymentProbeHost  string
	DeploymentBaseDomain string
}

// Load reads optional local .env files (without overriding existing OS env vars)
// and populates Config with safe defaults.
func Load() (Config, error) {
	// Load from current dir and/or repo root when running `go run ./cmd/api` from services/api.
	// Call godotenv.Load separately per path because it stops on the first missing file.
	for _, path := range []string{".env", "../../.env"} {
		_ = godotenv.Load(path)
	}

	cfg := Config{
		AppEnv:         getEnv("APP_ENV", "development"),
		HTTPPort:       getEnv("HTTP_PORT", "8080"),
		FrontendOrigin: strings.TrimRight(getEnv("FRONTEND_ORIGIN", "http://localhost:5173"), "/"),
		AdminEmail:     strings.ToLower(getEnv("ADMIN_EMAIL", "")),
		DatabaseURL:    getEnv("DATABASE_URL", ""),
		RedisAddr:      getEnv("REDIS_ADDR", "localhost:6379"),

		PaymentProvider:             getEnv("PAYMENT_PROVIDER", "sumopod_sandbox"),
		SumopodPaymentBaseURL:       strings.TrimRight(getEnv("SUMOPOD_PAYMENT_BASE_URL", "https://api-pay-sandbox.sumopod.com"), "/"),
		SumopodPaymentAPIKey:        getEnv("SUMOPOD_PAYMENT_API_KEY", ""),
		SumopodWebhookSigningSecret: getEnv("SUMOPOD_WEBHOOK_SIGNING_SECRET", ""),
		SumopodWebhookToken:         getEnv("SUMOPOD_WEBHOOK_TOKEN", ""),

		AIProvider: getEnv("AI_PROVIDER", "gemini"),
		AIAPIKey:   getEnv("AI_API_KEY", ""),

		SMTPHost: getEnv("SMTP_HOST", ""),
		SMTPPort: getEnv("SMTP_PORT", "587"),
		SMTPUser: getEnv("SMTP_USER", ""),
		SMTPPass: getEnv("SMTP_PASS", ""),
		SMTPFrom: getEnv("SMTP_FROM", ""),

		GoogleClientID:     getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURL:  getEnv("GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/auth/google/callback"),

		TurnstileSiteKey:   getEnv("TURNSTILE_SITE_KEY", ""),
		TurnstileSecretKey: getEnv("TURNSTILE_SECRET_KEY", ""),

		DeploymentPublicHost: getEnv("DEPLOYMENT_PUBLIC_HOST", ""),
		DeploymentProbeHost:  getEnv("DEPLOYMENT_PROBE_HOST", ""),
		DeploymentBaseDomain: strings.ToLower(getEnv("DEPLOYMENT_BASE_DOMAIN", "")),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Validate checks mandatory configuration fields without leaking secret values.
func (c Config) Validate() error {
	if c.HTTPPort == "" {
		return errors.New("HTTP_PORT must not be empty")
	}
	if c.FrontendOrigin == "" {
		return errors.New("FRONTEND_ORIGIN must not be empty")
	}
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL must be set (copy .env.example to .env)")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}
