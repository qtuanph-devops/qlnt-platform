package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

func TestRepositoryIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect admin pool: %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		t.Fatalf("ping database: %v", err)
	}
	defer adminPool.Close()

	schema := fmt.Sprintf("identity_test_%d", time.Now().UnixNano())
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse database URL: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect test schema: %v", err)
	}
	defer func() {
		pool.Close()
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		_, _ = adminPool.Exec(dropCtx, "DROP SCHEMA IF EXISTS "+quotedSchema+" CASCADE")
	}()

	migration, err := os.ReadFile("../../../migrations/000001_init.up.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	for _, statement := range strings.Split(string(migration), ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply migration statement: %v", err)
		}
	}

	repository := New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))

	phone := "0901234567"
	age := int64(30)
	alice, err := repository.CreateAccount(ctx, identity.NewAccount{
		Name:             "alice",
		PasswordHash:     "hash-a",
		Role:             identity.RoleUser,
		Activation:       true,
		DateCreated:      "05/12/2026",
		FullName:         "Alice Nguyen",
		Email:            "alice@example.com",
		Phone:            &phone,
		Age:              &age,
		ApartmentNumbers: []string{"A102", "A101"},
	})
	if err != nil {
		t.Fatalf("create alice: %v", err)
	}
	if alice.User.ID == 0 || alice.Resident == nil || alice.Resident.ID == 0 {
		t.Fatalf("alice = %+v", alice)
	}
	if len(alice.Resident.ApartmentNumbers) != 2 ||
		alice.Resident.ApartmentNumbers[0] != "A101" ||
		alice.Resident.ApartmentNumbers[1] != "A102" {
		t.Fatalf("alice apartments = %v", alice.Resident.ApartmentNumbers)
	}

	loaded, err := repository.GetAccountByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("load alice: %v", err)
	}
	if loaded.User.Name != "alice" || loaded.Resident.Email != "alice@example.com" {
		t.Fatalf("loaded alice = %+v", loaded)
	}
	if _, err := repository.GetAccountByID(ctx, 999999); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("missing account error = %v", err)
	}

	nameExists, err := repository.NameExists(ctx, "alice")
	if err != nil || !nameExists {
		t.Fatalf("name exists = %v/%v", nameExists, err)
	}
	emailExists, err := repository.EmailExists(ctx, "alice@example.com")
	if err != nil || !emailExists {
		t.Fatalf("email exists = %v/%v", emailExists, err)
	}

	if _, err := repository.CreateAccount(ctx, identity.NewAccount{
		Name: "alice", PasswordHash: "hash", Role: identity.RoleUser, DateCreated: "05/12/2026",
		FullName: "Duplicate", Email: "duplicate@example.com",
	}); !errors.Is(err, identity.ErrUsernameTaken) {
		t.Fatalf("duplicate name error = %v", err)
	}
	if _, err := repository.CreateAccount(ctx, identity.NewAccount{
		Name: "duplicate", PasswordHash: "hash", Role: identity.RoleUser, DateCreated: "05/12/2026",
		FullName: "Duplicate", Email: "alice@example.com",
	}); !errors.Is(err, identity.ErrEmailTaken) {
		t.Fatalf("duplicate email error = %v", err)
	}

	status := identity.StatusThuongTru
	bob, err := repository.CreateAccount(ctx, identity.NewAccount{
		Name:             "bob",
		PasswordHash:     "hash-b",
		Role:             identity.RoleUser,
		Activation:       true,
		DateCreated:      "05/12/2026",
		FullName:         "Bob Tran",
		Email:            "bob@example.com",
		ApartmentNumbers: []string{"B202"},
		Status:           &status,
	})
	if err != nil {
		t.Fatalf("create bob: %v", err)
	}

	accounts, err := repository.ListAccounts(ctx)
	if err != nil {
		t.Fatalf("list accounts: %v", err)
	}
	if len(accounts) != 2 || accounts[0].User.Name != "alice" || accounts[1].User.Name != "bob" {
		t.Fatalf("accounts = %+v", accounts)
	}

	residents, err := repository.ListResidents(ctx, identity.ResidentFilter{FullName: "ali"})
	if err != nil || len(residents) != 1 || residents[0].Resident.FullName != "Alice Nguyen" {
		t.Fatalf("filter full name = %+v/%v", residents, err)
	}
	if residents[0].Username == nil || *residents[0].Username != "alice" {
		t.Fatalf("filter username = %v", residents[0].Username)
	}

	residents, err = repository.ListResidents(ctx, identity.ResidentFilter{Status: identity.StatusThuongTru})
	if err != nil || len(residents) != 1 || residents[0].Resident.FullName != "Bob Tran" {
		t.Fatalf("filter status = %+v/%v", residents, err)
	}

	residents, err = repository.ListResidents(ctx, identity.ResidentFilter{
		Username: "ali",
		Status:   identity.StatusThuongTru,
		Logic:    "OR",
	})
	if err != nil || len(residents) != 2 {
		t.Fatalf("filter or = %+v/%v", residents, err)
	}

	residents, err = repository.ListResidents(ctx, identity.ResidentFilter{Logic: "OR"})
	if err != nil || len(residents) != 0 {
		t.Fatalf("empty or = %+v/%v", residents, err)
	}

	if err := repository.SetActivation(ctx, bob.User.ID, false); err != nil {
		t.Fatalf("deactivate bob: %v", err)
	}
	activation := false
	residents, err = repository.ListResidents(ctx, identity.ResidentFilter{Activation: &activation})
	if err != nil || len(residents) != 1 || residents[0].Resident.FullName != "Bob Tran" {
		t.Fatalf("filter activation = %+v/%v", residents, err)
	}
	if err := repository.SetActivation(ctx, 999999, true); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("missing activation error = %v", err)
	}

	batch, err := repository.GetResidentsByIDs(ctx, []int64{alice.Resident.ID, bob.Resident.ID})
	if err != nil || len(batch) != 2 {
		t.Fatalf("batch residents = %+v/%v", batch, err)
	}
	emptyBatch, err := repository.GetResidentsByIDs(ctx, nil)
	if err != nil || len(emptyBatch) != 0 {
		t.Fatalf("empty batch = %+v/%v", emptyBatch, err)
	}

	bobResident, err := repository.GetResidentByUserID(ctx, bob.User.ID)
	if err != nil || len(bobResident.ApartmentNumbers) != 1 || bobResident.ApartmentNumbers[0] != "B202" {
		t.Fatalf("bob resident = %+v/%v", bobResident, err)
	}

	newName := "Alice Updated"
	newApartments := []string{"A201"}
	activation = false
	updated, err := repository.UpdateAccount(ctx, alice.User.ID, identity.AccountUpdate{
		FullName:         &newName,
		ApartmentNumbers: &newApartments,
		Activation:       &activation,
	})
	if err != nil {
		t.Fatalf("update alice: %v", err)
	}
	if updated.Resident.FullName != "Alice Updated" || updated.User.Activation {
		t.Fatalf("updated alice = %+v", updated)
	}
	if len(updated.Resident.ApartmentNumbers) != 1 || updated.Resident.ApartmentNumbers[0] != "A201" {
		t.Fatalf("updated apartments = %v", updated.Resident.ApartmentNumbers)
	}

	newStatus := identity.StatusTamTru
	updated, err = repository.UpdateAccount(ctx, alice.User.ID, identity.AccountUpdate{Status: &newStatus})
	if err != nil || updated.Resident.Status == nil || *updated.Resident.Status != identity.StatusTamTru {
		t.Fatalf("updated status = %+v/%v", updated, err)
	}

	duplicateEmail := "bob@example.com"
	if _, err := repository.UpdateAccount(ctx, alice.User.ID, identity.AccountUpdate{Email: &duplicateEmail}); !errors.Is(err, identity.ErrEmailTaken) {
		t.Fatalf("update duplicate email error = %v", err)
	}

	adminCreated, err := repository.EnsureAdminAccount(ctx, identity.NewAccount{
		Name:         "admin",
		PasswordHash: "admin-hash",
		Role:         identity.RoleAdmin,
		Activation:   true,
		DateCreated:  "05/12/2026",
		FullName:     "Admin User",
		Email:        "admin@gmail.com",
	})
	if err != nil || !adminCreated {
		t.Fatalf("ensure admin = %v/%v", adminCreated, err)
	}
	adminCreated, err = repository.EnsureAdminAccount(ctx, identity.NewAccount{
		Name:         "admin",
		PasswordHash: "admin-hash",
		Role:         identity.RoleAdmin,
		Activation:   true,
		DateCreated:  "05/12/2026",
		FullName:     "Admin User",
		Email:        "admin@gmail.com",
	})
	if err != nil || adminCreated {
		t.Fatalf("second ensure admin = %v/%v", adminCreated, err)
	}
	adminAccount, err := repository.GetAccountByUsername(ctx, "admin")
	if err != nil || adminAccount.User.Role != identity.RoleAdmin || adminAccount.Resident == nil {
		t.Fatalf("admin account = %+v/%v", adminAccount, err)
	}

	if err := repository.DeleteAccount(ctx, bob.User.ID); err != nil {
		t.Fatalf("delete bob: %v", err)
	}
	if _, err := repository.GetAccountByID(ctx, bob.User.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("deleted account error = %v", err)
	}
	if _, err := repository.GetResidentByID(ctx, bob.Resident.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("deleted resident error = %v", err)
	}
	if err := repository.DeleteAccount(ctx, bob.User.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("second delete error = %v", err)
	}
}
