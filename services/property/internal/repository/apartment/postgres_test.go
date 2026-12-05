package apartment

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	domain "github.com/qtuanph-devops/qlnt-platform/services/property/internal/domain/apartment"
)

func TestBuildFilterQueryAndAllConditions(t *testing.T) {
	minArea := 30.0
	maxArea := 50.0
	filter := domain.Filter{
		ApartmentNumber: "A000",
		RoomNumber:      "20",
		Floors:          []int32{1, 2},
		MinArea:         &minArea,
		MaxArea:         &maxArea,
		Statuses:        []string{"VACANT", "RENT"},
		Types:           []string{"KIOT"},
		Logic:           domain.FilterLogicAnd,
	}

	query, args := buildFilterQuery(filter)

	if !strings.Contains(query, "WHERE ") {
		t.Fatalf("query has no WHERE: %s", query)
	}
	if !strings.Contains(query, " AND ") {
		t.Fatalf("AND query has no AND: %s", query)
	}
	if !strings.HasSuffix(query, "ORDER BY a.id") {
		t.Fatalf("query is not ordered by a.id: %s", query)
	}
	for placeholder := 1; placeholder <= 7; placeholder++ {
		if !strings.Contains(query, "$"+string(rune('0'+placeholder))) {
			t.Fatalf("query missing placeholder $%d: %s", placeholder, query)
		}
	}
	if len(args) != 7 {
		t.Fatalf("len(args) = %d, want 7", len(args))
	}
	if args[0] != "%A000%" || args[1] != "%20%" {
		t.Fatalf("like args = %v", args[:2])
	}
	if !reflect.DeepEqual(args[2], []int32{1, 2}) {
		t.Fatalf("floor arg = %v", args[2])
	}
	if args[3] != 30.0 || args[4] != 50.0 {
		t.Fatalf("area args = %v", args[3:5])
	}
	if !reflect.DeepEqual(args[5], []string{"VACANT", "RENT"}) {
		t.Fatalf("status arg = %v", args[5])
	}
	if !reflect.DeepEqual(args[6], []string{"KIOT"}) {
		t.Fatalf("type arg = %v", args[6])
	}
}

func TestBuildFilterQueryOrUsesIndependentBranches(t *testing.T) {
	minArea := 30.0
	maxArea := 50.0
	filter := domain.Filter{
		MinArea:  &minArea,
		MaxArea:  &maxArea,
		Statuses: []string{"OCCUPIED"},
		Logic:    domain.FilterLogicOr,
	}

	query, args := buildFilterQuery(filter)

	if !strings.Contains(query, " OR ") {
		t.Fatalf("OR query has no OR: %s", query)
	}
	if strings.Contains(query, " AND ") {
		t.Fatalf("OR query contains AND: %s", query)
	}
	if !strings.Contains(query, "a.area::float8 >= $1") ||
		!strings.Contains(query, "a.area::float8 <= $2") {
		t.Fatalf("minArea/maxArea are not independent branches: %s", query)
	}
	if len(args) != 3 {
		t.Fatalf("len(args) = %d, want 3", len(args))
	}
}

func TestBuildFilterQueryWithoutConditionsHasNoWhere(t *testing.T) {
	query, args := buildFilterQuery(domain.Filter{Logic: domain.FilterLogicAnd})

	if strings.Contains(query, "WHERE") {
		t.Fatalf("query has WHERE without conditions: %s", query)
	}
	if len(args) != 0 {
		t.Fatalf("len(args) = %d, want 0", len(args))
	}
}

func TestBuildFilterQueryDoesNotEscapeLikeWildcards(t *testing.T) {
	query, args := buildFilterQuery(domain.Filter{
		ApartmentNumber: "%A%",
		Logic:           domain.FilterLogicAnd,
	})

	if !strings.Contains(query, "ILIKE $1") {
		t.Fatalf("query = %s", query)
	}
	if args[0] != "%%A%%" {
		t.Fatalf("arg = %q, want wildcard preserved", args[0])
	}
}

func TestPostgresRepositoryReadIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping database: %v", err)
	}

	var hasApartments bool
	if err := pool.QueryRow(ctx,
		`SELECT to_regclass('public.apartments') IS NOT NULL`,
	).Scan(&hasApartments); err != nil {
		t.Fatalf("check schema: %v", err)
	}
	if !hasApartments {
		t.Skip("apartments table not found; run migrations first")
	}

	repository := NewPostgresRepository(pool, nil)

	apartments, err := repository.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for i := 1; i < len(apartments); i++ {
		if apartments[i-1].ID >= apartments[i].ID {
			t.Fatalf("apartments are not ordered by id: %d then %d", apartments[i-1].ID, apartments[i].ID)
		}
	}

	adminApartments, err := repository.ListAll(ctx)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	for _, item := range adminApartments {
		if item.ResidentIDs == nil {
			t.Fatalf("apartment %d has nil ResidentIDs", item.ID)
		}
	}

	floors, err := repository.Floors(ctx)
	if err != nil {
		t.Fatalf("floors: %v", err)
	}
	for i := 1; i < len(floors); i++ {
		if floors[i-1] >= floors[i] {
			t.Fatalf("floors are not ascending: %v", floors)
		}
	}

	empty, err := repository.Filter(ctx, domain.Filter{Logic: domain.FilterLogicOr})
	if err != nil {
		t.Fatalf("filter OR without conditions: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("OR without conditions returned %d apartments, want 0", len(empty))
	}

	occupants, err := repository.ListOccupantIDs(ctx, 3)
	if err != nil {
		t.Fatalf("list occupant ids: %v", err)
	}
	if occupants == nil {
		t.Fatal("ListOccupantIDs returned nil, want non-nil slice")
	}
}
