package config

import "testing"

func TestConfigValidate(t *testing.T) {
	t.Run("valid config passes", func(t *testing.T) {
		cfg := Config{
			AppEnv:         "development",
			HTTPPort:       "8080",
			FrontendOrigin: "http://localhost:5173",
			DatabaseURL:    "postgres://app:app_password@localhost:5432/clouddeck?sslmode=disable",
			RedisAddr:      "localhost:6379",
		}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("expected valid config, got error: %v", err)
		}
	})

	t.Run("missing DATABASE_URL fails", func(t *testing.T) {
		cfg := Config{
			AppEnv:         "development",
			HTTPPort:       "8080",
			FrontendOrigin: "http://localhost:5173",
		}
		if err := cfg.Validate(); err == nil {
			t.Fatal("expected error when DATABASE_URL is empty")
		}
	})
}
