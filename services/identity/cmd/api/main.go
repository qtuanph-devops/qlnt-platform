package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/config"
	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/platform"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/repository/postgres"
	redisstore "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/repository/redis"
	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/security"
)

const (
	shutdownTimeout  = 10 * time.Second
	bootstrapTimeout = 15 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("identity service failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := platform.NewLogger("identity")
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	jwtKey, err := cfg.JWTKey()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := platform.NewDBPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer platform.CloseDBPool(pool)

	redisClient, err := redisstore.NewClient(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() {
		_ = redisClient.Close()
	}()

	stores, err := redisstore.New(redisClient, "identity")
	if err != nil {
		return err
	}
	issuer, err := security.NewJWTIssuer(jwtKey, security.TokenTTL)
	if err != nil {
		return err
	}
	service, err := identity.NewService(identity.Dependencies{
		Repository:      postgres.New(pool, logger),
		Hasher:          security.NewPasswordHasher(),
		Tokens:          issuer,
		Registrations:   stores.Registrations,
		OTPs:            stores.OTPs,
		Mailer:          security.NewSMTPMailer(smtpConfig(cfg)),
		OTPGenerator:    security.NewOTPGenerator(),
		RegistrationIDs: security.NewRegistrationIDGenerator(),
	})
	if err != nil {
		return err
	}

	bootstrapCtx, cancelBootstrap := context.WithTimeout(ctx, bootstrapTimeout)
	created, err := service.EnsureAdmin(bootstrapCtx, cfg.AdminPassword)
	cancelBootstrap()
	if err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	if created {
		logger.Info("bootstrap admin created", "username", identity.SuperAdminUsername)
	}

	if cfg.InternalToken == "" {
		logger.Warn("IDENTITY_INTERNAL_TOKEN is not set; internal API requests will be rejected")
	}
	if cfg.SMTPHost == "" {
		logger.Warn("SMTP_HOST is not set; OTP endpoints will fail until SMTP is configured")
	}
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := httpapi.NewRouter(httpapi.Dependencies{
		Config: cfg,
		Logger: logger,
		JWTKey: jwtKey,
		Ready: func(checkCtx context.Context) error {
			if err := platform.PingDB(checkCtx, pool); err != nil {
				return err
			}
			return pingRedis(checkCtx, redisClient)
		},
		Services: httpapi.Services{
			Auth:     service,
			User:     service,
			Admin:    service,
			Internal: service,
		},
	})

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("identity service listening",
			"addr", server.Addr,
			"cors_allowed_origins", cfg.CORSAllowedOrigins,
			"registration_cookie_secure", cfg.RegistrationCookieSecure,
			"smtp_configured", cfg.SMTPHost != "",
		)
		err := server.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serverErr <- err
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown HTTP server: %w", err)
	}

	logger.Info("identity service stopped")
	return nil
}

func smtpConfig(cfg *config.Config) security.SMTPConfig {
	startTLS := cfg.SMTPStartTLS
	return security.SMTPConfig{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.SMTPFrom,
		StartTLS: &startTLS,
	}
}

func pingRedis(ctx context.Context, client *redis.Client) error {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	return nil
}
