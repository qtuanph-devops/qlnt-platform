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

	billingclient "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/client/billing"
	identityclient "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/client/identity"
	propertyclient "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/client/property"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/config"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/consumer"
	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/platform"
	"github.com/qtuanph-devops/qlnt-platform/services/notification/internal/repository/postgres"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("notification service failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := platform.NewLogger("notification")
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

	redisClient, err := platform.NewRedisClient(ctx, cfg.RedisURL, logger)
	if err != nil {
		return err
	}
	redisCache := platform.NewRedisCache(redisClient, "notification", logger)
	if redisClient != nil {
		defer func() {
			_ = redisClient.Close()
		}()
		logger.Info("notification redis cache and outbox lock enabled")
	} else {
		logger.Info("REDIS_URL not set; notification redis features disabled")
	}

	if cfg.InternalToken == "" {
		logger.Warn("NOTIFICATION_INTERNAL_TOKEN is not set; internal API requests will be rejected")
	}
	warnMissingToken(logger, "IDENTITY_INTERNAL_TOKEN", cfg.IdentityInternalToken)
	warnMissingToken(logger, "PROPERTY_INTERNAL_TOKEN", cfg.PropertyInternalToken)
	warnMissingToken(logger, "BILLING_INTERNAL_TOKEN", cfg.BillingInternalToken)
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	identity := identityclient.New(cfg.IdentityBaseURL, cfg.IdentityInternalToken)
	property := propertyclient.New(cfg.PropertyBaseURL, cfg.PropertyInternalToken)
	billing := billingclient.New(cfg.BillingBaseURL, cfg.BillingInternalToken)

	store := postgres.New(pool)
	service := domain.NewService(store, identity)
	if redisCache != nil {
		service.SetCache(redisCache)
	}
	processor := consumer.NewProcessor(property, service)
	workerOpts := consumer.Options{
		PollInterval: cfg.OutboxPollInterval,
		DeadLetters:  store,
		Logger:       logger,
	}
	if redisCache != nil {
		workerOpts.Locker = redisCache
	}
	worker := consumer.New(billing, processor, workerOpts)

	router := httpapi.NewRouter(httpapi.Dependencies{
		Config:   cfg,
		Logger:   logger,
		JWTKey:   jwtKey,
		Admin:    service,
		User:     service,
		Internal: service,
		Ready: func(ctx context.Context) error {
			return platform.PingDB(ctx, pool)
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

	appCtx, cancelApp := context.WithCancel(ctx)
	defer cancelApp()

	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(appCtx)
	}()

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("notification service listening",
			"addr", server.Addr,
			"cors_allowed_origins", cfg.CORSAllowedOrigins,
			"outbox_poll_interval", cfg.OutboxPollInterval.String(),
		)
		err := server.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		serverErr <- err
	}()

	select {
	case err := <-serverErr:
		cancelApp()
		<-workerDone
		if err != nil {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()

	shutdownErr := server.Shutdown(shutdownCtx)
	cancelApp()
	select {
	case <-workerDone:
	case <-shutdownCtx.Done():
		logger.Warn("outbox worker did not stop before the shutdown deadline")
	}
	if shutdownErr != nil {
		return fmt.Errorf("shutdown HTTP server: %w", shutdownErr)
	}

	logger.Info("notification service stopped")
	return nil
}

func warnMissingToken(logger *slog.Logger, name, value string) {
	if value == "" {
		logger.Warn("internal token is not set; outbound internal calls may be rejected", "token", name)
	}
}
