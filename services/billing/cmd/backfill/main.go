// Command backfill copies legacy bills from the core database into the billing
// service database and reconciles the result.
//
// It is a one-shot migration job: safe to rerun, never deletes billing rows.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/qtuanph-devops/qlnt-platform/services/billing/internal/backfill"
)

const (
	exitOK        = 0
	exitFatal     = 1
	exitReconcile = 2
	reportText    = "text"
	reportJSON    = "json"
	serviceName   = "billing-backfill"
)

func main() {
	os.Exit(run())
}

func run() int {
	format := flag.String("format", reportText, "report format: text or json")
	flag.Usage = usage
	flag.Parse()

	if *format != reportText && *format != reportJSON {
		_, _ = fmt.Fprintf(os.Stderr, "invalid -format %q: expected %q or %q\n", *format, reportText, reportJSON)
		return exitFatal
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})).
		With("service", serviceName)
	slog.SetDefault(logger)

	cfg, err := backfill.LoadConfigFromEnv()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		return exitFatal
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	corePool, err := backfill.Connect(ctx, cfg.CoreDatabaseURL, serviceName+"-core", "CORE_DATABASE_URL")
	if err != nil {
		logger.Error("cannot connect to core database", "error", err)
		return exitFatal
	}
	defer corePool.Close()

	targetPool, err := backfill.Connect(ctx, cfg.TargetDatabaseURL, serviceName+"-target", "BILLING_DATABASE_URL")
	if err != nil {
		logger.Error("cannot connect to billing database", "error", err)
		return exitFatal
	}
	defer targetPool.Close()

	var propertyPool *pgxpool.Pool
	if cfg.PropertyDatabaseURL != "" {
		propertyPool, err = backfill.Connect(ctx, cfg.PropertyDatabaseURL, serviceName+"-property", "PROPERTY_DATABASE_URL/PROPERTY_SERVICE_DATABASE_URL")
		if err != nil {
			logger.Error("cannot connect to property database", "error", err)
			return exitFatal
		}
		defer propertyPool.Close()
	}

	runner, err := backfill.NewRunner(corePool, targetPool, propertyPool, cfg, logger)
	if err != nil {
		logger.Error("cannot create backfill runner", "error", err)
		return exitFatal
	}

	report, runErr := runner.Run(ctx)
	if report != nil {
		if runErr != nil {
			report.Error = runErr.Error()
		}
		if renderErr := renderReport(*format, report); renderErr != nil {
			logger.Error("cannot render report", "error", renderErr)
			return exitFatal
		}
	}

	if runErr != nil {
		logger.Error("backfill failed", "error", runErr)
		return exitFatal
	}
	if report != nil && report.Reconciliation.Failed {
		logger.Error("reconciliation failed",
			"failed_checks", report.Reconciliation.FailedChecks(),
		)
		return exitReconcile
	}

	return exitOK
}

func renderReport(format string, report *backfill.Report) error {
	if format == reportJSON {
		return backfill.RenderJSON(os.Stdout, report)
	}
	return backfill.RenderText(os.Stdout, report)
}

func usage() {
	out := flag.CommandLine.Output()
	_, _ = fmt.Fprintf(out, "Usage: backfill [-format text|json]\n\n")
	_, _ = fmt.Fprintf(out, "Required environment variables:\n")
	_, _ = fmt.Fprintf(out, "  CORE_DATABASE_URL      PostgreSQL URL of the legacy core database (bluemoon_db)\n")
	_, _ = fmt.Fprintf(out, "  BILLING_DATABASE_URL   PostgreSQL URL of the billing database (qlnt_billing)\n\n")
	_, _ = fmt.Fprintf(out, "Optional environment variables:\n")
	_, _ = fmt.Fprintf(out, "  DRY_RUN=true           read-only run: load, plan, report, write nothing (default true)\n")
	_, _ = fmt.Fprintf(out, "  BATCH_SIZE=500         rows per write transaction (%d-%d)\n",
		backfill.MinBatchSize, backfill.MaxBatchSize)
	_, _ = fmt.Fprintf(out, "  PROPERTY_DATABASE_URL  property DB for the optional orphan-bill check\n")
	_, _ = fmt.Fprintf(out, "  PROPERTY_SERVICE_DATABASE_URL  alias for the same property DB (preferred)\n\n")
	_, _ = fmt.Fprintf(out, "Exit codes: 0 success, 1 fatal error, 2 reconciliation failed\n")
}
