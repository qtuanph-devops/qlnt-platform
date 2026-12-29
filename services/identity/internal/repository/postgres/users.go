package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

const userSelectColumns = `u.id, u.name, u.password_hash, u.role, u.activation, u.resident_id, u.date_created`

// GetAccountByID returns one account or ErrNotFound.
func (r *Repository) GetAccountByID(ctx context.Context, id int64) (*identity.Account, error) {
	return r.accountBy(ctx, r.pool, "u.id = $1", id)
}

// GetAccountByUsername returns one account or ErrNotFound.
func (r *Repository) GetAccountByUsername(ctx context.Context, name string) (*identity.Account, error) {
	return r.accountBy(ctx, r.pool, "u.name = $1", name)
}

// GetAccountByEmail returns one account by case-insensitive resident email or ErrNotFound.
func (r *Repository) GetAccountByEmail(ctx context.Context, email string) (*identity.Account, error) {
	user, err := scanUser(r.pool.QueryRow(
		ctx,
		"SELECT "+userSelectColumns+" FROM users u JOIN residents r ON u.resident_id = r.id WHERE lower(r.email) = lower($1)",
		email,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, identity.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan account by email: %w", err)
	}
	account := &identity.Account{User: *user}
	if user.ResidentID == nil {
		return account, nil
	}
	resident, err := r.getResidentByID(ctx, r.pool, *user.ResidentID)
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			return account, nil
		}
		return nil, err
	}
	account.Resident = resident
	return account, nil
}

// ListAccounts returns every account ordered by user ID.
func (r *Repository) ListAccounts(ctx context.Context) ([]identity.Account, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+userSelectColumns+" FROM users u ORDER BY u.id")
	if err != nil {
		return nil, fmt.Errorf("query accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]identity.Account, 0)
	residentIDs := make([]int64, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan account: %w", err)
		}
		accounts = append(accounts, identity.Account{User: *user})
		if user.ResidentID != nil {
			residentIDs = append(residentIDs, *user.ResidentID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate accounts: %w", err)
	}

	residents, err := r.residentsByIDs(ctx, residentIDs)
	if err != nil {
		return nil, err
	}
	for index := range accounts {
		residentID := accounts[index].User.ResidentID
		if residentID == nil {
			continue
		}
		accounts[index].Resident = residents[*residentID]
	}
	return accounts, nil
}

// CreateAccount inserts a resident, its apartments and the user atomically.
func (r *Repository) CreateAccount(ctx context.Context, input identity.NewAccount) (*identity.Account, error) {
	var userID int64
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		residentID, err := insertResident(ctx, tx, input)
		if err != nil {
			return err
		}
		if err := insertApartments(ctx, tx, residentID, input.ApartmentNumbers); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
INSERT INTO users (name, password_hash, role, activation, resident_id, date_created)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id`,
			input.Name, input.PasswordHash, input.Role, input.Activation, residentID, input.DateCreated,
		).Scan(&userID)
		if err != nil {
			return mapUniqueViolation(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r.GetAccountByID(ctx, userID)
}

// UpdateAccount applies a partial update atomically.
func (r *Repository) UpdateAccount(ctx context.Context, id int64, input identity.AccountUpdate) (*identity.Account, error) {
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		var residentID *int64
		err := tx.QueryRow(ctx, `SELECT resident_id FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&residentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return identity.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock account: %w", err)
		}

		if err := updateUserFields(ctx, tx, id, input); err != nil {
			return err
		}

		if hasResidentUpdate(input) {
			if residentID == nil {
				return identity.ErrNotFound
			}
			if err := updateResidentFields(ctx, tx, *residentID, input); err != nil {
				return err
			}
			if input.ApartmentNumbers != nil {
				if err := replaceApartments(ctx, tx, *residentID, *input.ApartmentNumbers); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r.GetAccountByID(ctx, id)
}

// DeleteAccount removes the user and its resident.
func (r *Repository) DeleteAccount(ctx context.Context, id int64) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		var residentID *int64
		err := tx.QueryRow(ctx, `SELECT resident_id FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&residentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return identity.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load account for delete: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		if residentID != nil {
			if _, err := tx.Exec(ctx, `DELETE FROM residents WHERE id = $1`, *residentID); err != nil {
				return fmt.Errorf("delete resident: %w", err)
			}
		}
		return nil
	})
}

// SetActivation updates activation and reports a missing account.
func (r *Repository) SetActivation(ctx context.Context, id int64, active bool) error {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET activation = $2 WHERE id = $1`, id, active)
	if err != nil {
		return fmt.Errorf("set activation: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return identity.ErrNotFound
	}
	return nil
}

// NameExists reports whether users.name is taken.
func (r *Repository) NameExists(ctx context.Context, name string) (bool, error) {
	return exists(ctx, r.pool, `SELECT EXISTS (SELECT 1 FROM users WHERE name = $1)`, name)
}

// EmailExists reports whether residents.email is taken.
func (r *Repository) EmailExists(ctx context.Context, email string) (bool, error) {
	return exists(ctx, r.pool, `SELECT EXISTS (SELECT 1 FROM residents WHERE email = $1)`, email)
}

// EnsureAdminAccount creates the built-in admin once.
func (r *Repository) EnsureAdminAccount(ctx context.Context, input identity.NewAccount) (bool, error) {
	created := false
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		created = false
		var locked int
		if err := tx.QueryRow(ctx,
			`SELECT 1 FROM (SELECT pg_advisory_xact_lock(hashtext('identity:bootstrap:admin'))) AS bootstrap_lock`,
		).Scan(&locked); err != nil {
			return fmt.Errorf("lock admin bootstrap: %w", err)
		}

		var existingID int64
		err := tx.QueryRow(ctx, `SELECT id FROM users WHERE name = $1`, input.Name).Scan(&existingID)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check admin user: %w", err)
		}

		var residentID int64
		err = tx.QueryRow(ctx, `SELECT id FROM residents WHERE email = $1`, input.Email).Scan(&residentID)
		if errors.Is(err, pgx.ErrNoRows) {
			residentID, err = insertResident(ctx, tx, input)
			if err != nil {
				return err
			}
			if err := insertApartments(ctx, tx, residentID, input.ApartmentNumbers); err != nil {
				return err
			}
		} else if err != nil {
			return fmt.Errorf("check admin resident: %w", err)
		}

		_, err = tx.Exec(ctx, `
INSERT INTO users (name, password_hash, role, activation, resident_id, date_created)
VALUES ($1, $2, $3, $4, $5, $6)`,
			input.Name, input.PasswordHash, input.Role, input.Activation, residentID, input.DateCreated,
		)
		if err != nil {
			return mapUniqueViolation(err)
		}
		created = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return created, nil
}

func (r *Repository) accountBy(ctx context.Context, q querier, where string, arg any) (*identity.Account, error) {
	user, err := scanUser(q.QueryRow(ctx, "SELECT "+userSelectColumns+" FROM users u WHERE "+where, arg))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, identity.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan account: %w", err)
	}

	account := &identity.Account{User: *user}
	if user.ResidentID == nil {
		return account, nil
	}
	resident, err := r.getResidentByID(ctx, q, *user.ResidentID)
	if err != nil {
		if errors.Is(err, identity.ErrNotFound) {
			return account, nil
		}
		return nil, err
	}
	account.Resident = resident
	return account, nil
}

func scanUser(row pgx.Row) (*identity.User, error) {
	var user identity.User
	if err := row.Scan(
		&user.ID,
		&user.Name,
		&user.PasswordHash,
		&user.Role,
		&user.Activation,
		&user.ResidentID,
		&user.DateCreated,
	); err != nil {
		return nil, err
	}
	return &user, nil
}

func insertResident(ctx context.Context, tx pgx.Tx, input identity.NewAccount) (int64, error) {
	var residentID int64
	err := tx.QueryRow(ctx, `
INSERT INTO residents (full_name, email, phone, age, gender, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id`,
		input.FullName, input.Email, input.Phone, input.Age, input.Gender, input.Status,
	).Scan(&residentID)
	if err != nil {
		return 0, mapUniqueViolation(err)
	}
	return residentID, nil
}

func insertApartments(ctx context.Context, tx pgx.Tx, residentID int64, apartments []string) error {
	for _, number := range apartments {
		if _, err := tx.Exec(ctx,
			`INSERT INTO resident_apartment_numbers (resident_id, apartment_number) VALUES ($1, $2)`,
			residentID, number,
		); err != nil {
			return fmt.Errorf("insert apartment number: %w", err)
		}
	}
	return nil
}

func updateUserFields(ctx context.Context, tx pgx.Tx, id int64, input identity.AccountUpdate) error {
	sets := make([]string, 0, 4)
	args := make([]any, 0, 5)
	add := func(column string, value any) {
		args = append(args, value)
		sets = append(sets, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	if input.Name != nil {
		add("name", *input.Name)
	}
	if input.PasswordHash != nil {
		add("password_hash", *input.PasswordHash)
	}
	if input.Role != nil {
		add("role", *input.Role)
	}
	if input.Activation != nil {
		add("activation", *input.Activation)
	}
	if len(sets) == 0 {
		return nil
	}

	args = append(args, id)
	query := "UPDATE users SET " + strings.Join(sets, ", ") + fmt.Sprintf(" WHERE id = $%d", len(args))
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return mapUniqueViolation(err)
	}
	return nil
}

func updateResidentFields(ctx context.Context, tx pgx.Tx, residentID int64, input identity.AccountUpdate) error {
	sets := make([]string, 0, 6)
	args := make([]any, 0, 7)
	add := func(column string, value any) {
		args = append(args, value)
		sets = append(sets, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	if input.FullName != nil {
		add("full_name", *input.FullName)
	}
	if input.Email != nil {
		add("email", *input.Email)
	}
	if input.Phone != nil {
		add("phone", nullableString(*input.Phone))
	}
	if input.Age != nil {
		add("age", *input.Age)
	}
	if input.Gender != nil {
		add("gender", nullableString(*input.Gender))
	}
	if input.Status != nil {
		add("status", nullableString(*input.Status))
	}
	if len(sets) == 0 {
		return nil
	}

	args = append(args, residentID)
	query := "UPDATE residents SET " + strings.Join(sets, ", ") + fmt.Sprintf(" WHERE id = $%d", len(args))
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return mapUniqueViolation(err)
	}
	return nil
}

func replaceApartments(ctx context.Context, tx pgx.Tx, residentID int64, apartments []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM resident_apartment_numbers WHERE resident_id = $1`, residentID); err != nil {
		return fmt.Errorf("clear apartment numbers: %w", err)
	}
	return insertApartments(ctx, tx, residentID, apartments)
}

func hasResidentUpdate(input identity.AccountUpdate) bool {
	return input.FullName != nil ||
		input.Email != nil ||
		input.Phone != nil ||
		input.Age != nil ||
		input.Gender != nil ||
		input.ApartmentNumbers != nil ||
		input.Status != nil
}

func nullableString(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

func exists(ctx context.Context, q querier, query string, arg any) (bool, error) {
	var found bool
	if err := q.QueryRow(ctx, query, arg).Scan(&found); err != nil {
		return false, fmt.Errorf("check existence: %w", err)
	}
	return found, nil
}
