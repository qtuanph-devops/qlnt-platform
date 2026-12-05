package occupancy

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"reflect"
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

func stringPointer(value string) *string { return &value }
