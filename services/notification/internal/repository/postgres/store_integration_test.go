package postgres

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/qtuanph-devops/qlnt-platform/services/notification/internal/domain"
)

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	databaseName, err := databaseNameFromDSN(dsn)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	if !isSafeIntegrationDatabase(databaseName) {
		t.Skipf("TEST_DATABASE_URL database %q must contain _test or _review", databaseName)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatalf("ping test database: %v", err)
	}
	t.Cleanup(pool.Close)

	var hasSchema bool
	if err := pool.QueryRow(context.Background(),
		`SELECT to_regclass('public.notifications') IS NOT NULL
		    AND to_regclass('public.manual_notifications') IS NOT NULL
		    AND to_regclass('public.notification_batches') IS NOT NULL
		    AND to_regclass('public.notification_dead_letters') IS NOT NULL`,
	).Scan(&hasSchema); err != nil {
		t.Fatalf("check schema: %v", err)
	}
	if !hasSchema {
		t.Skip("notification schema not found; run migrations first")
	}

	if _, err := pool.Exec(context.Background(),
		`TRUNCATE notifications, manual_notifications, notification_batches, notification_dead_letters RESTART IDENTITY`,
	); err != nil {
		t.Fatalf("truncate notification tables: %v", err)
	}
	return pool
}

func databaseNameFromDSN(dsn string) (string, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return "", err
	}
	return config.ConnConfig.Database, nil
}

func isSafeIntegrationDatabase(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(name, "_test") || strings.Contains(name, "_review")
}

func TestIntegrationDatabaseGuard(t *testing.T) {
	for _, testCase := range []struct {
		dsn  string
		name string
		safe bool
	}{
		{dsn: "postgres://user:pass@localhost:5432/qlnt_notification_test?sslmode=disable", name: "qlnt_notification_test", safe: true},
		{dsn: "postgres://user:pass@localhost:5432/qlnt_notification_review?sslmode=disable", name: "qlnt_notification_review", safe: true},
		{dsn: "postgres://user:pass@localhost:5432/qlnt_notification?sslmode=disable", name: "qlnt_notification", safe: false},
		{dsn: "postgres://user:pass@localhost:5432/production?sslmode=disable", name: "production", safe: false},
	} {
		name, err := databaseNameFromDSN(testCase.dsn)
		if err != nil {
			t.Fatalf("parse %q: %v", testCase.dsn, err)
		}
		if name != testCase.name {
			t.Fatalf("database name = %q, want %q", name, testCase.name)
		}
		if got := isSafeIntegrationDatabase(name); got != testCase.safe {
			t.Fatalf("safe(%q) = %v, want %v", name, got, testCase.safe)
		}
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func TestStoreIntegration(t *testing.T) {
	pool := integrationPool(t)
	store := New(pool)
	ctx := context.Background()

	source := "100:7"
	created, isNew, err := store.CreateNotificationIdempotent(ctx, domain.CreateNotificationInput{
		ResidentID:    7,
		Message:       "first",
		LinkHeader:    stringPtr("Bill: water"),
		LinkAPI:       stringPtr("/bills/5/payment"),
		SourceEventID: &source,
	})
	if err != nil {
		t.Fatalf("create idempotent: %v", err)
	}
	if !isNew || created.ID == 0 {
		t.Fatalf("created=%+v isNew=%v", created, isNew)
	}

	replayed, isNew, err := store.CreateNotificationIdempotent(ctx, domain.CreateNotificationInput{
		ResidentID:    7,
		Message:       "second attempt",
		SourceEventID: &source,
	})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if isNew || replayed.ID != created.ID {
		t.Fatalf("replay=%+v isNew=%v", replayed, isNew)
	}
	if countRows(t, pool, "notifications") != 1 {
		t.Fatal("idempotent insert created a duplicate")
	}

	manual, err := store.CreateManual(ctx, "broadcast", []int64{7, 8})
	if err != nil {
		t.Fatalf("create manual: %v", err)
	}
	if manual.ID == 0 || len(manual.ResidentIDs) != 2 {
		t.Fatalf("manual = %+v", manual)
	}
	if countRows(t, pool, "notifications") != 3 {
		t.Fatal("manual notification did not create one row per resident")
	}
	if countRows(t, pool, "manual_notifications") != 1 {
		t.Fatal("manual row missing")
	}

	items, err := store.ListByResident(ctx, 7)
	if err != nil {
		t.Fatalf("list resident: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("resident items = %d, want 2", len(items))
	}
	if items[0].ID < items[1].ID {
		t.Fatalf("items are not newest first: %v", []int64{items[0].ID, items[1].ID})
	}

	if err := store.MarkRead(ctx, items[0].ID, 7); err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if err := store.MarkRead(ctx, items[0].ID, 8); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-resident mark err = %v", err)
	}
	if err := store.MarkAllRead(ctx, 7); err != nil {
		t.Fatalf("mark all read: %v", err)
	}
	afterRead, err := store.ListByResident(ctx, 7)
	if err != nil {
		t.Fatalf("list after read: %v", err)
	}
	for _, item := range afterRead {
		if !item.IsRead {
			t.Fatalf("item %d is still unread", item.ID)
		}
	}
	residentEight, err := store.ListByResident(ctx, 8)
	if err != nil {
		t.Fatalf("list resident 8: %v", err)
	}
	if len(residentEight) != 1 || residentEight[0].IsRead {
		t.Fatalf("resident 8 inbox = %+v, want one unread item", residentEight)
	}
	if err := store.Delete(ctx, residentEight[0].ID, 7); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-resident delete err = %v", err)
	}
	residentEightAfter, err := store.ListByResident(ctx, 8)
	if err != nil || len(residentEightAfter) != 1 {
		t.Fatalf("resident 8 row disappeared after cross-resident delete: %+v err=%v", residentEightAfter, err)
	}

	if err := store.Delete(ctx, items[0].ID, 7); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := store.Delete(ctx, items[0].ID, 7); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second delete err = %v", err)
	}

	now := time.Now().UTC()
	if err := store.UpsertBatch(ctx, "admin", []int64{1, 2}, now.Add(30*time.Minute)); err != nil {
		t.Fatalf("upsert batch: %v", err)
	}
	batch, err := store.GetActiveBatch(ctx, "admin", now)
	if err != nil {
		t.Fatalf("get batch: %v", err)
	}
	if len(batch.UserIDs) != 2 || batch.UserIDs[0] != 1 {
		t.Fatalf("batch = %+v", batch)
	}
	if _, err := store.GetActiveBatch(ctx, "admin", now.Add(31*time.Minute)); !errors.Is(err, domain.ErrBatchExpired) {
		t.Fatalf("expired batch err = %v, want ErrBatchExpired", err)
	}

	if err := store.CompleteBatch(ctx, *batch, "batch message", []int64{9}, now); err != nil {
		t.Fatalf("complete batch: %v", err)
	}
	if _, err := store.GetActiveBatch(ctx, "admin", now); !errors.Is(err, domain.ErrBatchNotFound) {
		t.Fatalf("completed batch err = %v", err)
	}
	if err := store.CompleteBatch(ctx, *batch, "again", []int64{9}, now); !errors.Is(err, domain.ErrBatchChanged) {
		t.Fatalf("second complete err = %v", err)
	}
	if countRows(t, pool, "manual_notifications") != 2 {
		t.Fatal("batch manual row missing")
	}

	manualItems, err := store.ListManual(ctx)
	if err != nil {
		t.Fatalf("list manual: %v", err)
	}
	if len(manualItems) != 2 {
		t.Fatalf("manual items = %d, want 2", len(manualItems))
	}
}

func TestStoreRejectsExpiredAndReplacedBatchSnapshots(t *testing.T) {
	pool := integrationPool(t)
	store := New(pool)
	ctx := context.Background()
	now := time.Now().UTC()

	if err := store.UpsertBatch(ctx, "expired-admin", []int64{1}, now.Add(30*time.Minute)); err != nil {
		t.Fatalf("upsert expired batch: %v", err)
	}
	expiredSnapshot, err := store.GetActiveBatch(ctx, "expired-admin", now)
	if err != nil {
		t.Fatalf("get expired snapshot: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE notification_batches SET expires_at = $2 WHERE admin_username = $1`,
		"expired-admin", now.Add(-time.Minute)); err != nil {
		t.Fatalf("expire batch: %v", err)
	}
	if err := store.CompleteBatch(ctx, *expiredSnapshot, "expired message", []int64{1}, now); !errors.Is(err, domain.ErrBatchExpired) {
		t.Fatalf("expired complete err = %v, want ErrBatchExpired", err)
	}
	if countRows(t, pool, "notifications") != 0 || countRows(t, pool, "manual_notifications") != 0 {
		t.Fatal("expired batch must not create notifications")
	}

	if err := store.UpsertBatch(ctx, "replace-admin", []int64{1}, now.Add(30*time.Minute)); err != nil {
		t.Fatalf("upsert first replace batch: %v", err)
	}
	oldSnapshot, err := store.GetActiveBatch(ctx, "replace-admin", now)
	if err != nil {
		t.Fatalf("get old snapshot: %v", err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := store.UpsertBatch(ctx, "replace-admin", []int64{2, 3}, now.Add(30*time.Minute)); err != nil {
		t.Fatalf("replace batch: %v", err)
	}
	if err := store.CompleteBatch(ctx, *oldSnapshot, "old message", []int64{1}, now); !errors.Is(err, domain.ErrBatchChanged) {
		t.Fatalf("replaced complete err = %v, want ErrBatchChanged", err)
	}
	current, err := store.GetActiveBatch(ctx, "replace-admin", now)
	if err != nil {
		t.Fatalf("get current batch: %v", err)
	}
	if !reflect.DeepEqual(current.UserIDs, []int64{2, 3}) {
		t.Fatalf("current batch users = %v, want [2 3]", current.UserIDs)
	}
	if countRows(t, pool, "notifications") != 0 || countRows(t, pool, "manual_notifications") != 0 {
		t.Fatal("replaced batch must not create notifications")
	}
}

func TestStoreDeadLetterUpsert(t *testing.T) {
	pool := integrationPool(t)
	store := New(pool)
	ctx := context.Background()

	deadLetter := domain.DeadLetter{
		EventID:   99,
		Payload:   []byte(`{"billId":1}`),
		LastError: "first failure",
		Attempts:  5,
	}
	if err := store.RecordDeadLetter(ctx, deadLetter); err != nil {
		t.Fatalf("record dead letter: %v", err)
	}
	deadLetter.LastError = "second failure"
	deadLetter.Attempts = 6
	if err := store.RecordDeadLetter(ctx, deadLetter); err != nil {
		t.Fatalf("re-record dead letter: %v", err)
	}
	if countRows(t, pool, "notification_dead_letters") != 1 {
		t.Fatal("dead letter upsert created a duplicate")
	}
	var attempts int
	var lastError string
	if err := pool.QueryRow(ctx, `SELECT attempts, last_error FROM notification_dead_letters WHERE event_id = 99`).
		Scan(&attempts, &lastError); err != nil {
		t.Fatalf("query dead letter: %v", err)
	}
	if attempts != 6 || lastError != "second failure" {
		t.Fatalf("dead letter attempts=%d error=%q", attempts, lastError)
	}
}

func stringPtr(value string) *string { return &value }
