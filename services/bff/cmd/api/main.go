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

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/billing"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/identity"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/client/property"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/config"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/bff/internal/http/router"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/platform"
	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/service"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("bff service failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := platform.NewLogger("bff")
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

	redisClient, err := platform.NewRedisClient(ctx, cfg.RedisURL, logger)
	if err != nil {
		return err
	}
	redisCache := platform.NewRedisCache(redisClient, "bff", logger)
	if redisClient != nil {
		defer func() {
			_ = redisClient.Close()
		}()
		logger.Info("bff redis epoch cache enabled")
	} else {
		logger.Info("REDIS_URL not set; bff redis cache disabled")
	}

	timeout := time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	identityClient := identity.New(cfg.IdentityBaseURL, cfg.IdentityInternalToken, timeout)
	propertyClient := property.New(cfg.PropertyBaseURL, cfg.PropertyInternalToken, timeout)
	billingClient := billing.New(cfg.BillingBaseURL, cfg.BillingInternalToken, timeout)
	orchestrator := service.New(identityClient, propertyClient, billingClient)
	if redisCache != nil {
		orchestrator.SetCache(redisCache)
	}

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := httpapi.New(httpapi.Dependencies{
		Config:  cfg,
		Service: orchestrator,
		JWTKey:  jwtKey,
		Logger:  logger,
	})

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           engine,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("bff service listening",
			"addr", server.Addr,
			"cors_allowed_origins", cfg.CORSAllowedOrigins,
			"identity_base_url", cfg.IdentityBaseURL,
			"property_base_url", cfg.PropertyBaseURL,
			"billing_base_url", cfg.BillingBaseURL,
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

	logger.Info("bff service stopped")
	return nil
}
