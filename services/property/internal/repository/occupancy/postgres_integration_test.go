package occupancy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/occupancy"
)

func TestOccupancyRepositoryIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping database: %v", err)
	}

	var hasSchema bool
	if err := pool.QueryRow(ctx,
		`SELECT to_regclass('public.apartments') IS NOT NULL
		    AND to_regclass('public.apartment_occupancies') IS NOT NULL
		    AND to_regclass('public.resident_projection') IS NOT NULL`,
	).Scan(&hasSchema); err != nil {
		t.Fatalf("check schema: %v", err)
	}
	if !hasSchema {
		t.Skip("property schema not found; run migrations first")
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repository := NewPostgresRepository(pool, logger)

	t.Run("assign and remove", func(t *testing.T) {
		apartmentID, apartmentNumber := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		residentID := insertTestResident(t, ctx, pool)

		first, err := repository.Assign(ctx, apartmentID, residentID, "integration-assign-1")
		if err != nil {
			t.Fatalf("assign first: %v", err)
		}
		if !first.FirstOccupancy {
			t.Fatalf("firstOccupancy = false, want true")
		}
		assertApartmentStatus(t, ctx, pool, apartmentID, domain.StatusRent)

		second, err := repository.Assign(ctx, apartmentID, residentID, "integration-assign-2")
		if err != nil {
			t.Fatalf("assign second: %v", err)
		}
		if second.FirstOccupancy {
			t.Fatalf("second firstOccupancy = true, want false")
		}
		assertApartmentStatus(t, ctx, pool, apartmentID, domain.StatusRent)

		removed, err := repository.Remove(ctx, apartmentID, residentID)
		if err != nil {
			t.Fatalf("remove: %v", err)
		}
		if !removed.BecameVacant {
			t.Fatalf("becameVacant = false, want true")
		}
		assertApartmentStatus(t, ctx, pool, apartmentID, domain.StatusVacant)

		removedAgain, err := repository.Remove(ctx, apartmentID, residentID)
		if err != nil {
			t.Fatalf("remove again: %v", err)
		}
		if removedAgain.BecameVacant {
			t.Fatalf("second becameVacant = true, want false")
		}
		if removedAgain.ApartmentStatus == nil || *removedAgain.ApartmentStatus != domain.StatusVacant {
			t.Fatalf("apartment status = %v, want VACANT", removedAgain.ApartmentStatus)
		}
		_ = apartmentNumber
	})

	t.Run("sync resident apartments", func(t *testing.T) {
		firstID, firstNumber := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		secondID, secondNumber := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		residentID := insertTestResident(t, ctx, pool)

		result, err := repository.SyncResidentApartments(ctx, residentID, []string{firstNumber})
		if err != nil {
			t.Fatalf("sync first: %v", err)
		}
		if !reflect.DeepEqual(result.Added, []string{firstNumber}) {
			t.Fatalf("added = %v, want [%s]", result.Added, firstNumber)
		}
		if !reflect.DeepEqual(result.FirstOccupancyApartmentNumbers, []string{firstNumber}) {
			t.Fatalf("first = %v, want [%s]", result.FirstOccupancyApartmentNumbers, firstNumber)
		}
		assertApartmentStatus(t, ctx, pool, firstID, domain.StatusRent)

		result, err = repository.SyncResidentApartments(ctx, residentID, []string{firstNumber, secondNumber})
		if err != nil {
			t.Fatalf("sync add second: %v", err)
		}
		if !reflect.DeepEqual(result.Added, []string{secondNumber}) {
			t.Fatalf("added = %v, want [%s]", result.Added, secondNumber)
		}
		if !reflect.DeepEqual(result.FirstOccupancyApartmentNumbers, []string{secondNumber}) {
			t.Fatalf("first = %v, want [%s]", result.FirstOccupancyApartmentNumbers, secondNumber)
		}
		assertApartmentStatus(t, ctx, pool, secondID, domain.StatusRent)

		result, err = repository.SyncResidentApartments(ctx, residentID, []string{secondNumber})
		if err != nil {
			t.Fatalf("sync remove first: %v", err)
		}
		if !reflect.DeepEqual(result.Removed, []string{firstNumber}) {
			t.Fatalf("removed = %v, want [%s]", result.Removed, firstNumber)
		}
		assertApartmentStatus(t, ctx, pool, firstID, domain.StatusVacant)
		assertApartmentStatus(t, ctx, pool, secondID, domain.StatusRent)

		result, err = repository.SyncResidentApartments(ctx, residentID, nil)
		if err != nil {
			t.Fatalf("sync empty: %v", err)
		}
		if !reflect.DeepEqual(result.Removed, []string{secondNumber}) {
			t.Fatalf("removed = %v, want [%s]", result.Removed, secondNumber)
		}
		assertApartmentStatus(t, ctx, pool, secondID, domain.StatusVacant)
	})

	t.Run("projection upsert and delete", func(t *testing.T) {
		residentID := insertTestResident(t, ctx, pool)

		err := repository.UpsertProjection(ctx, domain.Projection{
			ResidentID: residentID,
			FullName:   "Updated Resident",
			Email:      stringPointer("updated@example.com"),
			Role:       stringPointer("RESIDENT"),
		})
		if err != nil {
			t.Fatalf("upsert projection: %v", err)
		}

		var fullName string
		if err := pool.QueryRow(ctx,
			`SELECT full_name FROM resident_projection WHERE resident_id = $1`,
			residentID,
		).Scan(&fullName); err != nil {
			t.Fatalf("query projection: %v", err)
		}
		if fullName != "Updated Resident" {
			t.Fatalf("full_name = %q, want Updated Resident", fullName)
		}

		if err := repository.DeleteProjection(ctx, residentID); err != nil {
			t.Fatalf("delete projection: %v", err)
		}
		var exists bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM resident_projection WHERE resident_id = $1)`,
			residentID,
		).Scan(&exists); err != nil {
			t.Fatalf("check deleted projection: %v", err)
		}
		if exists {
			t.Fatal("projection still exists after delete")
		}
	})
}

func TestOccupancyBillingStatusIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping database: %v", err)
	}

	repository := NewPostgresRepository(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))

	t.Run("migration adds not-null billing status defaulting to done", func(t *testing.T) {
		var (
			columnDefault *string
			isNullable    string
		)
		if err := pool.QueryRow(ctx, `SELECT column_default, is_nullable
FROM information_schema.columns
WHERE table_schema = 'public'
  AND table_name = 'apartment_occupancies'
  AND column_name = 'billing_status'`).Scan(&columnDefault, &isNullable); err != nil {
			t.Fatalf("billing_status column missing; run migrations: %v", err)
		}
		if isNullable != "NO" {
			t.Fatalf("billing_status is_nullable = %s, want NO", isNullable)
		}
		if columnDefault == nil || !strings.Contains(*columnDefault, "'DONE'") {
			t.Fatalf("billing_status default = %v, want 'DONE'", columnDefault)
		}

		// A row inserted without billing_status (seed/backfill style) must be
		// treated as already billed.
		apartmentID, _ := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		residentID := insertTestResident(t, ctx, pool)
		if _, err := pool.Exec(ctx, `INSERT INTO apartment_occupancies (apartment_id, resident_id, status)
VALUES ($1, $2, 'ACTIVE')`, apartmentID, residentID); err != nil {
			t.Fatalf("insert seed occupancy: %v", err)
		}
		if status := activeOccupancyBillingStatus(t, ctx, pool, apartmentID, residentID); status != domain.BillingStatusDone {
			t.Fatalf("seed occupancy billing status = %q, want DONE", status)
		}
	})

	t.Run("assign first occupancy is pending and survives a retry sync", func(t *testing.T) {
		apartmentID, number := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		residentID := insertTestResident(t, ctx, pool)

		assigned, err := repository.Assign(ctx, apartmentID, residentID, "billing-integration-assign")
		if err != nil {
			t.Fatalf("assign first occupancy: %v", err)
		}
		if !assigned.FirstOccupancy {
			t.Fatalf("firstOccupancy = false, want true")
		}

		occupancyID := activeOccupancyID(t, ctx, pool, apartmentID, residentID)
		if status := activeOccupancyBillingStatus(t, ctx, pool, apartmentID, residentID); status != domain.BillingStatusPending {
			t.Fatalf("assigned occupancy billing status = %q, want PENDING", status)
		}

		retry, err := repository.SyncResidentApartments(ctx, residentID, []string{number})
		if err != nil {
			t.Fatalf("retry sync after billing failure: %v", err)
		}
		if len(retry.Added) != 0 || len(retry.Removed) != 0 {
			t.Fatalf("retry sync diff = added %v removed %v, want empty", retry.Added, retry.Removed)
		}
		wantPending := []domain.FirstOccupancy{{ApartmentNumber: number, OccupancyID: occupancyID}}
		if !reflect.DeepEqual(retry.FirstOccupancy, wantPending) {
			t.Fatalf("retry firstOccupancy = %+v, want %+v", retry.FirstOccupancy, wantPending)
		}

		if err := repository.MarkBillingComplete(ctx, residentID, number); err != nil {
			t.Fatalf("mark billing complete: %v", err)
		}
		if status := activeOccupancyBillingStatus(t, ctx, pool, apartmentID, residentID); status != domain.BillingStatusDone {
			t.Fatalf("billing status after complete = %q, want DONE", status)
		}

		afterComplete, err := repository.SyncResidentApartments(ctx, residentID, []string{number})
		if err != nil {
			t.Fatalf("sync after billing complete: %v", err)
		}
		if len(afterComplete.FirstOccupancy) != 0 {
			t.Fatalf("firstOccupancy after complete = %+v, want empty", afterComplete.FirstOccupancy)
		}
		if status := activeOccupancyBillingStatus(t, ctx, pool, apartmentID, residentID); status != domain.BillingStatusDone {
			t.Fatalf("ordinary sync reset billing status to %q, want DONE", status)
		}

		if err := repository.MarkBillingComplete(ctx, residentID, number); err != nil {
			t.Fatalf("idempotent mark billing complete: %v", err)
		}
	})

	t.Run("sync first occupancy is pending with occupancy id", func(t *testing.T) {
		apartmentID, number := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		residentID := insertTestResident(t, ctx, pool)

		result, err := repository.SyncResidentApartments(ctx, residentID, []string{number})
		if err != nil {
			t.Fatalf("sync first occupancy: %v", err)
		}
		occupancyID := activeOccupancyID(t, ctx, pool, apartmentID, residentID)
		wantPending := []domain.FirstOccupancy{{ApartmentNumber: number, OccupancyID: occupancyID}}
		if !reflect.DeepEqual(result.FirstOccupancy, wantPending) {
			t.Fatalf("firstOccupancy = %+v, want %+v", result.FirstOccupancy, wantPending)
		}
		if !reflect.DeepEqual(result.FirstOccupancyApartmentNumbers, []string{number}) {
			t.Fatalf("firstOccupancyApartmentNumbers = %v, want [%s]", result.FirstOccupancyApartmentNumbers, number)
		}
		if status := activeOccupancyBillingStatus(t, ctx, pool, apartmentID, residentID); status != domain.BillingStatusPending {
			t.Fatalf("sync-created occupancy billing status = %q, want PENDING", status)
		}
	})

	t.Run("second occupant is done and not pending", func(t *testing.T) {
		apartmentID, number := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		firstResidentID := insertTestResident(t, ctx, pool)
		secondResidentID := insertTestResident(t, ctx, pool)

		first, err := repository.SyncResidentApartments(ctx, firstResidentID, []string{number})
		if err != nil {
			t.Fatalf("sync first resident: %v", err)
		}
		if len(first.FirstOccupancy) != 1 {
			t.Fatalf("first resident firstOccupancy = %+v, want one entry", first.FirstOccupancy)
		}

		second, err := repository.SyncResidentApartments(ctx, secondResidentID, []string{number})
		if err != nil {
			t.Fatalf("sync second resident: %v", err)
		}
		if len(second.FirstOccupancy) != 0 {
			t.Fatalf("second resident firstOccupancy = %+v, want empty", second.FirstOccupancy)
		}
		if len(second.FirstOccupancyApartmentNumbers) != 0 {
			t.Fatalf("second resident firstOccupancyApartmentNumbers = %v, want empty",
				second.FirstOccupancyApartmentNumbers)
		}
		if status := activeOccupancyBillingStatus(t, ctx, pool, apartmentID, secondResidentID); status != domain.BillingStatusDone {
			t.Fatalf("second occupant billing status = %q, want DONE", status)
		}

		// The first occupant's pending signal must remain untouched.
		if status := activeOccupancyBillingStatus(t, ctx, pool, apartmentID, firstResidentID); status != domain.BillingStatusPending {
			t.Fatalf("first occupant billing status = %q, want PENDING", status)
		}
	})

	t.Run("billing complete without active occupancy", func(t *testing.T) {
		_, number := insertTestApartment(t, ctx, pool, domain.StatusVacant)
		residentID := insertTestResident(t, ctx, pool)

		err := repository.MarkBillingComplete(ctx, residentID, number)
		if !errors.Is(err, domain.ErrOccupancyNotFound) {
			t.Fatalf("error = %v, want ErrOccupancyNotFound", err)
		}
	})
}

func TestListApartmentsByFloorsIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	var hasSchema bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.apartments') IS NOT NULL`).Scan(&hasSchema); err != nil {
		t.Fatalf("check schema: %v", err)
	}
	if !hasSchema {
		t.Skip("property schema not found; run migrations first")
	}

	repository := NewPostgresRepository(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	apartmentID, apartmentNumber := insertTestApartment(t, ctx, pool, domain.StatusVacant)

	items, err := repository.ListApartmentsByFloors(ctx, []int32{1})
	if err != nil {
		t.Fatalf("list by floors: %v", err)
	}
	found := false
	for _, item := range items {
		if item.ID == apartmentID {
			found = true
			if item.ApartmentNumber != apartmentNumber {
				t.Fatalf("number = %s, want %s", item.ApartmentNumber, apartmentNumber)
			}
		}
	}
	if !found {
		t.Fatalf("apartment %d not found in floor 1 result", apartmentID)
	}

	empty, err := repository.ListApartmentsByFloors(ctx, nil)
	if err != nil {
		t.Fatalf("list by empty floors: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty floors returned %d rows", len(empty))
	}
}

func TestSyncResidentApartmentsConcurrentTargetsDoNotMix(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse database config: %v", err)
	}
	poolConfig.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping database: %v", err)
	}

	var hasSchema bool
	if err := pool.QueryRow(ctx,
		`SELECT to_regclass('public.apartments') IS NOT NULL
		    AND to_regclass('public.apartment_occupancies') IS NOT NULL
		    AND to_regclass('public.resident_projection') IS NOT NULL`,
	).Scan(&hasSchema); err != nil {
		t.Fatalf("check schema: %v", err)
	}
	if !hasSchema {
		t.Skip("property schema not found; run migrations first")
	}

	repository := NewPostgresRepository(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	currentApartmentID, currentNumber := insertTestApartment(t, ctx, pool, domain.StatusVacant)
	_, targetOneNumber := insertTestApartment(t, ctx, pool, domain.StatusVacant)
	_, targetTwoNumber := insertTestApartment(t, ctx, pool, domain.StatusVacant)
	residentID := insertTestResident(t, ctx, pool)

	if _, err := repository.SyncResidentApartments(ctx, residentID, []string{currentNumber}); err != nil {
		t.Fatalf("seed resident apartment: %v", err)
	}

	// Hold a row lock on the current apartment. Both concurrent syncs must read
	// the current set before blocking on this lock, then race to apply their
	// full target set after it is released.
	blocker, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin blocker: %v", err)
	}
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		_ = blocker.Rollback(context.Background())
	}
	defer release()

	if _, err := blocker.Exec(ctx, `SELECT id FROM apartments WHERE id = $1 FOR UPDATE`, currentApartmentID); err != nil {
		t.Fatalf("lock current apartment: %v", err)
	}

	type syncOutcome struct {
		name string
		err  error
	}
	results := make(chan syncOutcome, 2)

	go func() {
		_, syncErr := repository.SyncResidentApartments(ctx, residentID, []string{targetOneNumber})
		results <- syncOutcome{name: "target-one", err: syncErr}
	}()
	waitForBlockedOccupancyTransactions(t, ctx, pool, 1)

	go func() {
		_, syncErr := repository.SyncResidentApartments(ctx, residentID, []string{targetTwoNumber})
		results <- syncOutcome{name: "target-two", err: syncErr}
	}()
	waitForBlockedOccupancyTransactions(t, ctx, pool, 2)

	release()

	for i := 0; i < 2; i++ {
		select {
		case outcome := <-results:
			if outcome.err != nil {
				t.Fatalf("%s sync failed: %v", outcome.name, outcome.err)
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for concurrent syncs: %v", ctx.Err())
		}
	}

	apartments, err := repository.ListResidentApartments(ctx, residentID)
	if err != nil {
		t.Fatalf("list final resident apartments: %v", err)
	}
	numbers := make([]string, 0, len(apartments))
	for _, apartment := range apartments {
		numbers = append(numbers, apartment.ApartmentNumber)
	}
	sort.Strings(numbers)

	// The final state must be exactly one complete request, never a mixture of
	// the two targets (which is what a lost-update race produces).
	allowed := [][]string{{targetOneNumber}, {targetTwoNumber}}
	for _, want := range allowed {
		if reflect.DeepEqual(numbers, want) {
			return
		}
	}
	t.Fatalf("final apartments = %v, want exactly one of %v", numbers, allowed)
}

func waitForBlockedOccupancyTransactions(t *testing.T, ctx context.Context, pool *pgxpool.Pool, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*)
FROM pg_stat_activity
WHERE state = 'active'
  AND wait_event_type = 'Lock'
  AND (query LIKE '%apartment_number = ANY%' OR query LIKE '%pg_advisory_xact_lock%')`).Scan(&count); err != nil {
			t.Fatalf("count blocked occupancy transactions: %v", err)
		}
		if count >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d blocked occupancy transactions, have %d", want, count)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("context ended waiting for blocked occupancy transactions: %v", ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func insertTestApartment(t *testing.T, ctx context.Context, pool *pgxpool.Pool, status string) (int64, string) {
	t.Helper()
	number := fmt.Sprintf("TEST-%d", time.Now().UnixNano())

	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO apartments
		(apartment_number, room_number, floor, area, status, type)
		VALUES ($1, 'T', 1, 50.0, $2, 'STANDARD')
		RETURNING id`, number, status).Scan(&id); err != nil {
		t.Fatalf("insert test apartment: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM apartments WHERE id = $1`, id)
	})
	return id, number
}

func insertTestResident(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int64 {
	t.Helper()
	residentID := time.Now().UnixNano()

	if _, err := pool.Exec(ctx, `INSERT INTO resident_projection
		(resident_id, full_name, email, role)
		VALUES ($1, 'Integration Resident', 'integration@example.com', 'RESIDENT')`,
		residentID); err != nil {
		t.Fatalf("insert test resident: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM resident_projection WHERE resident_id = $1`, residentID)
	})
	return residentID
}

func assertApartmentStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, apartmentID int64, want string) {
	t.Helper()
	var status *string
	if err := pool.QueryRow(ctx,
		`SELECT status FROM apartments WHERE id = $1`, apartmentID,
	).Scan(&status); err != nil {
		t.Fatalf("query apartment status: %v", err)
	}
	if status == nil || *status != want {
		t.Fatalf("apartment %d status = %v, want %s", apartmentID, status, want)
	}
}

func activeOccupancyID(t *testing.T, ctx context.Context, pool *pgxpool.Pool, apartmentID, residentID int64) int64 {
	t.Helper()
	var occupancyID int64
	if err := pool.QueryRow(ctx, `SELECT id
FROM apartment_occupancies
WHERE apartment_id = $1 AND resident_id = $2 AND status = 'ACTIVE'`,
		apartmentID, residentID).Scan(&occupancyID); err != nil {
		t.Fatalf("query active occupancy id: %v", err)
	}
	return occupancyID
}

func activeOccupancyBillingStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, apartmentID, residentID int64) string {
	t.Helper()
	var billingStatus string
	if err := pool.QueryRow(ctx, `SELECT billing_status
FROM apartment_occupancies
WHERE apartment_id = $1 AND resident_id = $2 AND status = 'ACTIVE'`,
		apartmentID, residentID).Scan(&billingStatus); err != nil {
		t.Fatalf("query active occupancy billing status: %v", err)
	}
	return billingStatus
}

func stringPointer(value string) *string { return &value }
