package platform

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultMaxConns          = int32(10)
	defaultMinConns          = int32(1)
	defaultMaxConnLifetime   = time.Hour
	defaultMaxConnIdleTime   = 30 * time.Minute
	defaultHealthCheckPeriod = time.Minute
	defaultConnectTimeout    = 5 * time.Second
	defaultPingTimeout       = 2 * time.Second
	defaultApplicationName   = "qlnt-platform"
)

// NewDBPool parses the URL, creates a pool and verifies connectivity. It keeps
// the shared pool settings aligned with the per-service pool helpers.
func NewDBPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return NewDBPoolForService(ctx, databaseURL, defaultApplicationName)
}

// NewDBPoolForService is NewDBPool with an explicit PostgreSQL
// application_name, which makes pool sessions attributable to a service.
func NewDBPoolForService(ctx context.Context, databaseURL, service string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}

	config.MaxConns = defaultMaxConns
	config.MinConns = defaultMinConns
	config.MaxConnLifetime = defaultMaxConnLifetime
	config.MaxConnIdleTime = defaultMaxConnIdleTime
	config.HealthCheckPeriod = defaultHealthCheckPeriod
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	if config.ConnConfig.RuntimeParams["application_name"] == "" {
		service = strings.TrimSpace(service)
		if service == "" {
			service = defaultApplicationName
		}
		config.ConnConfig.RuntimeParams["application_name"] = service
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// PingDB verifies that the pool can reach PostgreSQL.
func PingDB(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is not configured")
	}
	pingCtx, cancel := context.WithTimeout(ctx, defaultPingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

// CloseDBPool closes a pool when it is not nil.
func CloseDBPool(pool *pgxpool.Pool) {
	if pool != nil {
		pool.Close()
	}
}
