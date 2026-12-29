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

	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/config"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/platform"
	"github.com/qtuanph-devops/qlnt-platform/services/gateway/internal/proxy"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("gateway failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := platform.NewLogger("gateway")
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	upstreams := proxy.Upstreams{
		proxy.Identity:     cfg.IdentityURL,
		proxy.Property:     cfg.PropertyURL,
		proxy.Billing:      cfg.BillingURL,
		proxy.Notification: cfg.NotificationURL,
		proxy.BFF:          cfg.BFFURL,
		proxy.Reporting:    cfg.ReportingURL,
	}
	handler, err := proxy.NewHandler(upstreams, cfg.GatewayTimeout, logger)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	redisClient, err := platform.NewRedisClient(ctx, cfg.RedisURL, logger)
	if err != nil {
		return err
	}
	if redisClient != nil {
		defer func() {
			_ = redisClient.Close()
		}()
		logger.Info("gateway redis rate limiter enabled",
			"api_limit", cfg.RateLimitAPI,
			"auth_limit", cfg.RateLimitAuth,
			"window", cfg.RateLimitWindow.String(),
		)
	} else {
		logger.Info("REDIS_URL not set; gateway rate limiter disabled")
	}

	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := httpapi.NewRouter(httpapi.Dependencies{
		Config:      cfg,
		Logger:      logger,
		Upstream:    handler,
		RateLimiter: platform.NewRedisRateLimiter(redisClient),
	})

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      cfg.GatewayTimeout + 15*time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("gateway listening",
			"addr", server.Addr,
			"cors_allowed_origins", cfg.CORSAllowedOrigins,
			"gateway_timeout", cfg.GatewayTimeout,
			"identity_url", cfg.IdentityURL.Redacted(),
			"property_url", cfg.PropertyURL.Redacted(),
			"billing_url", cfg.BillingURL.Redacted(),
			"notification_url", cfg.NotificationURL.Redacted(),
			"bff_url", cfg.BFFURL.Redacted(),
			"reporting_url", cfg.ReportingURL.Redacted(),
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

	logger.Info("gateway stopped")
	return nil
}
