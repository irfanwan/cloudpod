package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"clouddeck/api/internal/admin"
	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/cache"
	"clouddeck/api/internal/config"
	"clouddeck/api/internal/database"
	"clouddeck/api/internal/deployment"
	"clouddeck/api/internal/httpx"
	"clouddeck/api/internal/marketplace"
	appmw "clouddeck/api/internal/middleware"
	"clouddeck/api/internal/payment"
	"clouddeck/api/internal/wallet"
)

type HealthResponse struct {
	Status      string `json:"status"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Timestamp   string `json:"timestamp"`
}

type ReadyResponse struct {
	Status    string            `json:"status"`
	Checks    map[string]string `json:"checks"`
	Timestamp string            `json:"timestamp"`
}

// Dependencies groups services required by HTTP routes.
type Dependencies struct {
	DB                 database.Pinger
	Cache              cache.Store
	AuthService        *auth.Service
	WalletService      *wallet.Service
	PaymentService     *payment.Service
	DeploymentService  *deployment.Service
	MarketplaceService *marketplace.Service
	AdminService       *admin.Service
}

// NewRouter builds the HTTP router with security middleware, probes, and API v1 routes.
func NewRouter(cfg config.Config, logger *slog.Logger, deps Dependencies) http.Handler {
	r := chi.NewRouter()

	if deps.DeploymentService != nil && cfg.DeploymentBaseDomain != "" {
		r.Use(deployment.SubdomainProxyMiddleware(deps.DeploymentService, cfg.DeploymentBaseDomain))
	}

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(appmw.RecoverJSON(logger))
	r.Use(appmw.RequestLogger(logger))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{cfg.FrontendOrigin},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Liveness probe: indicates the HTTP service process is running.
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, HealthResponse{
			Status:      "ok",
			Service:     "clouddeck-api",
			Environment: cfg.AppEnv,
			Timestamp:   time.Now().UTC().Format(time.RFC3339),
		})
	})

	// Readiness probe: verifies PostgreSQL connectivity before serving traffic.
	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UTC().Format(time.RFC3339)
		if deps.DB == nil {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, ReadyResponse{
				Status:    "not_ready",
				Checks:    map[string]string{"postgres": "not_configured"},
				Timestamp: now,
			})
			return
		}

		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := deps.DB.Ping(pingCtx); err != nil {
			logger.Warn("readiness_check_failed", "component", "postgres", "error", err)
			httpx.WriteJSON(w, http.StatusServiceUnavailable, ReadyResponse{
				Status:    "not_ready",
				Checks:    map[string]string{"postgres": "unavailable"},
				Timestamp: now,
			})
			return
		}

		checks := map[string]string{"postgres": "ok"}
		if deps.Cache != nil {
			if err := deps.Cache.Ping(pingCtx); err != nil {
				checks["redis"] = "unavailable"
			} else {
				checks["redis"] = "ok"
			}
		}

		httpx.WriteJSON(w, http.StatusOK, ReadyResponse{
			Status:    "ready",
			Checks:    checks,
			Timestamp: now,
		})
	})

	// Internal endpoint used by Caddy On-Demand TLS to validate active deployment subdomains.
	r.Get("/internal/caddy/ask", deployment.CaddyAskHandler(deps.DeploymentService))

	r.Route("/api/v1", func(r chi.Router) {
		if deps.PaymentService != nil {
			paymentHandler := payment.NewHandler(deps.PaymentService, logger)
			// Webhook endpoint is authenticated via Svix HMAC signature / X-Webhook-Token, not user cookies.
			r.Post("/webhooks/sumopod", paymentHandler.HandleSumopodWebhook)
		}

		if deps.AuthService != nil {
			authHandler := auth.NewHandler(deps.AuthService, logger, cfg.AppEnv == "production", cfg.FrontendOrigin)
			authRateLimit := appmw.RateLimitByIPWithStore(deps.Cache, "auth", 20, time.Minute)

			r.Route("/auth", func(r chi.Router) {
				r.Get("/providers", authHandler.Providers)
				r.With(authRateLimit).Post("/otp/request", authHandler.RequestOTP)
				r.With(authRateLimit).Post("/otp/verify", authHandler.VerifyOTP)
				r.Get("/google/start", authHandler.GoogleStart)
				r.Get("/google/callback", authHandler.GoogleCallback)
				r.With(authRateLimit).Post("/register", authHandler.Register)
				r.With(authRateLimit).Post("/login", authHandler.Login)
				r.Post("/logout", authHandler.Logout)
			})

			r.Group(func(r chi.Router) {
				r.Use(auth.RequireAuth(deps.AuthService))
				r.Get("/me", authHandler.Me)

				if deps.WalletService != nil {
					walletHandler := wallet.NewHandler(deps.WalletService, logger)
					r.Get("/wallet", walletHandler.GetWallet)
					r.Get("/wallet/transactions", walletHandler.ListTransactions)
				}

				if deps.PaymentService != nil {
					paymentHandler := payment.NewHandler(deps.PaymentService, logger)
					r.Get("/wallet/topup-options", paymentHandler.GetTopupOptions)
					r.Post("/wallet/topups", paymentHandler.CreateTopup)
					r.Get("/wallet/topups/{id}", paymentHandler.GetTopup)
				}

				if deps.DeploymentService != nil {
					deployHandler := deployment.NewHandler(deps.DeploymentService, logger)
					r.Get("/deployment-templates", deployHandler.ListTemplates)
					r.Post("/deployments", deployHandler.CreateDeployment)
					r.Get("/deployments", deployHandler.ListDeployments)
					r.Get("/deployments/{id}", deployHandler.GetDeployment)
					r.Post("/deployments/{id}/start", deployHandler.StartDeployment)
					r.Post("/deployments/{id}/stop", deployHandler.StopDeployment)
					r.Delete("/deployments/{id}", deployHandler.DeleteDeployment)
				}

				if deps.MarketplaceService != nil {
					aiHandler := marketplace.NewHandler(deps.MarketplaceService, logger)
					aiRateLimit := appmw.RateLimitByIPWithStore(deps.Cache, "ai", 15, time.Minute)
					r.Get("/ai/products", aiHandler.ListProducts)
					r.With(aiRateLimit).Post("/ai/usage", aiHandler.ExecuteUsage)
					r.Get("/ai/usage", aiHandler.ListUsages)
					r.Get("/ai/chats", aiHandler.ListChatSessions)
					r.Get("/ai/chats/{id}", aiHandler.GetChatSession)
					r.With(aiRateLimit).Post("/ai/chats/send", aiHandler.SendChatMessage)
					r.Delete("/ai/chats/{id}", aiHandler.DeleteChatSession)
					r.Get("/ai/keys", aiHandler.ListAPIKeys)
					r.Post("/ai/keys", aiHandler.CreateAPIKey)
					r.Delete("/ai/keys/{id}", aiHandler.DeleteAPIKey)
				}

				if deps.AdminService != nil {
					adminHandler := admin.NewHandler(deps.AdminService, logger)
					r.Route("/admin", func(r chi.Router) {
						r.Use(auth.RequireRole("admin"))
						r.Get("/overview", adminHandler.Overview)
						r.Get("/users", adminHandler.ListUsers)
						r.Patch("/users/{id}/role", adminHandler.UpdateUserRole)
						r.Patch("/users/{id}/status", adminHandler.UpdateUserStatus)
						r.Delete("/users/{id}", adminHandler.DeleteUser)
					})
				}
			})
		}

		if deps.MarketplaceService != nil {
			aiExternalHandler := marketplace.NewHandler(deps.MarketplaceService, logger)
			aiExternalRateLimit := appmw.RateLimitByIPWithStore(deps.Cache, "ai_external", 20, time.Minute)
			r.With(aiExternalRateLimit).Post("/ai/external/chat", aiExternalHandler.ExecuteExternalAPI)
		}
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "NOT_FOUND", "The requested endpoint was not found.")
	})

	return r
}
