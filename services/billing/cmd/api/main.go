package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	propertyclient "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/client/property"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/config"
	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
	httpapi "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/http"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/platform"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/reminder"
	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/repository/postgres"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("billing service failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := platform.NewLogger()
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
	redisCache := platform.NewRedisCache(redisClient, "billing", logger)
	if redisClient != nil {
		defer func() {
			_ = redisClient.Close()
		}()
		logger.Info("billing redis cache and reminder lock enabled")
	} else {
		logger.Info("REDIS_URL not set; billing redis features disabled")
	}

	if cfg.InternalToken == "" {
		logger.Warn("BILLING_INTERNAL_TOKEN is not set; internal API requests will be rejected")
	}
	if cfg.PropertyInternalToken == "" {
		logger.Warn("PROPERTY_INTERNAL_TOKEN is not set; property internal calls may be rejected")
	}
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}

	property := propertyclient.New(cfg.PropertyBaseURL, cfg.PropertyInternalToken)
	repository := postgres.New(pool, logger, cfg.QRBaseURL)
	billingService := domain.NewService(repository, property, cfg.QRBaseURL)
	if redisCache != nil {
		billingService.SetCache(redisCache)
	}

	jobCtx, cancelJobs := context.WithCancel(ctx)
	var reminderWG sync.WaitGroup
	if cfg.ReminderEnabled {
		runner := reminder.New(billingService, cfg.ReminderHour, logger)
		if redisCache != nil {
			runner.SetLocker(redisCache)
		}
		reminderWG.Add(1)
		go func() {
			defer reminderWG.Done()
			runner.Start(jobCtx)
		}()
		logger.Info("bill due-soon reminder enabled", "hour_utc", cfg.ReminderHour)
	} else {
		logger.Info("bill due-soon reminder disabled")
	}
	stopReminder := func() {
		cancelJobs()
		reminderWG.Wait()
	}
	defer stopReminder()

	router := httpapi.NewRouter(httpapi.Dependencies{
		Config:     cfg,
		DB:         pool,
		Logger:     logger,
		JWTKey:     jwtKey,
		Property:   property,
		Repository: repository,
		Service:    billingService,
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
		logger.Info("billing service listening",
			"addr", server.Addr,
			"property_base_url", cfg.PropertyBaseURL,
			"cors_allowed_origins", cfg.CORSAllowedOrigins,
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

	stopReminder()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown HTTP server: %w", err)
	}

	logger.Info("billing service stopped")
	return nil
}
