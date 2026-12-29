// Package postgres implements the billing repository with pgx.
package postgres

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/qtuanph-devops/qlnt-platform/services/billing/internal/domain"
)

// Repository is the pgx-backed billing repository.
type Repository struct {
	pool      *pgxpool.Pool
	logger    *slog.Logger
	qrBaseURL string
}

// New creates a billing repository.
func New(pool *pgxpool.Pool, logger *slog.Logger, qrBaseURL string) *Repository {
	if logger == nil {
		logger = slog.Default()
	}
	return &Repository{pool: pool, logger: logger, qrBaseURL: qrBaseURL}
}

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
