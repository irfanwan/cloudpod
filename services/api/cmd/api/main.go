package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"clouddeck/api/internal/admin"
	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/cache"
	"clouddeck/api/internal/config"
	"clouddeck/api/internal/database"
	"clouddeck/api/internal/deployment"
	"clouddeck/api/internal/marketplace"
	"clouddeck/api/internal/payment"
	"clouddeck/api/internal/server"
	"clouddeck/api/internal/wallet"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbPool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer dbPool.Close()

	var redisCache cache.Store
	if cfg.RedisAddr != "" {
		rc, err := cache.NewRedisClient(ctx, cfg.RedisAddr)
		if err != nil {
			logger.Warn("redis_unavailable_using_fallback", "addr", cfg.RedisAddr, "error", err)
		} else {
			defer rc.Close()
			redisCache = rc
			logger.Info("redis_connected", "addr", cfg.RedisAddr)
		}
	}

	authRepo := auth.NewPostgresRepository(dbPool)
	authService := auth.NewService(authRepo)
	if cfg.SMTPHost != "" {
		authService.SetMailer(auth.NewSMTPMailer(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, cfg.SMTPFrom))
	} else {
		authService.SetMailer(auth.NewDevLogMailer(logger))
	}
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		authService.SetGoogleOAuth(auth.NewGoogleOAuthClient(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL))
	}
	if cfg.TurnstileSiteKey != "" && cfg.TurnstileSecretKey != "" {
		authService.SetTurnstile(auth.NewTurnstileVerifier(cfg.TurnstileSiteKey, cfg.TurnstileSecretKey))
	}
	if cfg.AdminEmail != "" {
		authService.SetAdminEmail(cfg.AdminEmail)
	}
	walletRepo := wallet.NewPostgresRepository(dbPool)
	walletService := wallet.NewService(walletRepo)
	paymentRepo := payment.NewPostgresRepository(dbPool)
	sumopodClient := payment.NewSumopodClient(cfg.SumopodPaymentBaseURL, cfg.SumopodPaymentAPIKey)
	webhookVerifier := payment.NewWebhookVerifier(cfg.SumopodWebhookSigningSecret, cfg.SumopodWebhookToken)
	paymentService := payment.NewService(paymentRepo, walletService, sumopodClient, webhookVerifier, cfg.FrontendOrigin)

	var containerRuntime deployment.ContainerRuntime
	dockerRT, err := deployment.NewDockerRuntime()
	if err != nil {
		logger.Warn("docker_runtime_unavailable", "error", err)
	} else {
		defer dockerRT.Close()
		containerRuntime = dockerRT
	}
	deploymentRepo := deployment.NewPostgresRepository(dbPool)
	deploymentService := deployment.NewService(deploymentRepo, containerRuntime, walletService)
	if cfg.DeploymentPublicHost != "" {
		deploymentService.SetPublicHost(cfg.DeploymentPublicHost)
	}
	if cfg.DeploymentProbeHost != "" {
		deploymentService.SetProbeHost(cfg.DeploymentProbeHost)
	}
	if cfg.DeploymentBaseDomain != "" {
		deploymentService.SetBaseDomain(cfg.DeploymentBaseDomain)
	}
	if redisCache != nil {
		deploymentService.SetCache(redisCache)
	}

	var aiProvider marketplace.AIProvider
	if cfg.AIAPIKey != "" {
		aiProvider = marketplace.NewGeminiClient("", cfg.AIAPIKey)
	} else {
		aiProvider = marketplace.NewMockAIProvider()
	}
	marketplaceRepo := marketplace.NewPostgresRepository(dbPool)
	marketplaceService := marketplace.NewService(marketplaceRepo, walletService, aiProvider)
	if redisCache != nil {
		marketplaceService.SetCache(redisCache)
	}

	adminRepo := admin.NewPostgresRepository(dbPool)
	if cfg.AdminEmail != "" {
		if err := adminRepo.PromoteAdminByEmail(ctx, cfg.AdminEmail); err != nil {
			logger.Warn("promote_admin_email_failed", "error", err)
		}
	}
	adminService := admin.NewService(adminRepo, containerRuntime)

	addr := ":" + cfg.HTTPPort
	srv := &http.Server{
		Addr: addr,
		Handler: server.NewRouter(cfg, logger, server.Dependencies{
			DB:                 dbPool,
			Cache:              redisCache,
			AuthService:        authService,
			WalletService:      walletService,
			PaymentService:     paymentService,
			DeploymentService:  deploymentService,
			MarketplaceService: marketplaceService,
			AdminService:       adminService,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("starting clouddeck api",
			"addr", addr,
			"env", cfg.AppEnv,
			"frontend_origin", cfg.FrontendOrigin,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server exited unexpectedly", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down clouddeck api")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}

	logger.Info("clouddeck api stopped cleanly")
}
