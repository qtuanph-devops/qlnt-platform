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

	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/client"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/http/router"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/platform"
	"github.com/qtuanph-devops/qlnt-platform/services/reporting/internal/service"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("reporting service failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := platform.NewLogger("reporting")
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
	redisCache := platform.NewRedisCache(redisClient, "reporting", logger)
	if redisClient != nil {
		defer func() {
			_ = redisClient.Close()
		}()
		logger.Info("reporting redis epoch cache enabled")
	} else {
		logger.Info("REDIS_URL not set; reporting redis cache disabled")
	}

	timeout := time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	identityClient := client.NewIdentityClient(cfg.IdentityBaseURL, cfg.IdentityInternalToken, timeout)
	propertyClient := client.NewPropertyClient(cfg.PropertyBaseURL, cfg.PropertyInternalToken, timeout)
	billingClient := client.NewBillingClient(cfg.BillingBaseURL, cfg.BillingInternalToken, timeout)
	svc := service.New(identityClient, propertyClient, billingClient)
	if redisCache != nil {
		svc.SetCache(redisCache)
	}

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := router.New(router.Dependencies{
		Config:  cfg,
		Service: svc,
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
		logger.Info("reporting service listening",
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

	logger.Info("reporting service stopped")
	return nil
}
