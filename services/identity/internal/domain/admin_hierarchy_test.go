package identity_test

import (
	"context"
	"errors"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

type hierarchyFixture struct {
	harness     *testHarness
	accounts    map[string]identity.Account
	created     *identity.NewAccount
	updated     *identity.AccountUpdate
	deletedIDs  []int64
	activations []activationRecord
}

type activationRecord struct {
	id     int64
	active bool
}

func newHierarchyFixture() *hierarchyFixture {
	fixture := &hierarchyFixture{
		harness:  newHarness(),
		accounts: make(map[string]identity.Account),
	}
	for _, account := range []identity.Account{
		accountFixture(1, "admin", identity.RoleAdmin, "admin@example.com"),
		accountFixture(2, "admin2", identity.RoleAdmin, "admin2@example.com"),
		accountFixture(4, "admin3", identity.RoleAdmin, "admin3@example.com"),
		accountFixture(3, "alice", identity.RoleUser, "alice@example.com"),
	} {
		fixture.accounts[account.User.Name] = account
	}

	fixture.harness.repo.getByNameFn = func(_ context.Context, name string) (*identity.Account, error) {
		account, ok := fixture.accounts[name]
		if !ok {
			return nil, identity.ErrNotFound
		}
		copied := account
		return &copied, nil
	}
	fixture.harness.repo.getByIDFn = func(_ context.Context, id int64) (*identity.Account, error) {
		for _, account := range fixture.accounts {
			if account.User.ID == id {
				copied := account
				return &copied, nil
			}
		}
		return nil, identity.ErrNotFound
	}
	fixture.harness.repo.createFn = func(_ context.Context, input identity.NewAccount) (*identity.Account, error) {
		fixture.created = &input
		return &identity.Account{
			User: identity.User{
				ID:           10,
				Name:         input.Name,
				PasswordHash: input.PasswordHash,
				Role:         input.Role,
				Activation:   true,
			},
			Resident: &identity.Resident{ID: 10, FullName: input.FullName, Email: input.Email},
		}, nil
	}
	fixture.harness.repo.updateFn = func(_ context.Context, id int64, input identity.AccountUpdate) (*identity.Account, error) {
		fixture.updated = &input
		for _, account := range fixture.accounts {
			if account.User.ID == id {
				copied := account
				return &copied, nil
			}
		}
		return nil, identity.ErrNotFound
	}
	fixture.harness.repo.deleteFn = func(_ context.Context, id int64) error {
		fixture.deletedIDs = append(fixture.deletedIDs, id)
		return nil
	}
	fixture.harness.repo.setActivationFn = func(_ context.Context, id int64, active bool) error {
		fixture.activations = append(fixture.activations, activationRecord{id: id, active: active})
		return nil
	}
	return fixture
}

func TestAdminHierarchyManageTable(t *testing.T) {
	cases := []struct {
		name      string
		actor     string
		targetID  int64
		activate  bool
		wantError error
	}{
		{"super deletes user", "admin", 3, false, nil},
		{"super deletes other admin", "admin", 2, false, nil},
		{"super cannot delete self", "admin", 1, false, identity.ErrForbidden},
		{"non-super deletes user", "admin2", 3, false, nil},
		{"non-super cannot delete other admin", "admin2", 4, false, identity.ErrForbidden},
		{"non-super cannot delete self", "admin2", 2, false, identity.ErrForbidden},
		{"super activates user", "admin", 3, true, nil},
		{"super activates other admin", "admin", 2, true, nil},
		{"super cannot activate self", "admin", 1, true, identity.ErrForbidden},
		{"non-super activates user", "admin2", 3, true, nil},
		{"non-super cannot activate other admin", "admin2", 4, true, identity.ErrForbidden},
		{"non-super cannot activate self", "admin2", 2, true, identity.ErrForbidden},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newHierarchyFixture()
			var err error
			if testCase.activate {
				err = fixture.harness.service.SetActivationAs(context.Background(), testCase.actor, testCase.targetID, true)
			} else {
				err = fixture.harness.service.DeleteOwnedUserAs(context.Background(), testCase.actor, testCase.targetID)
			}
			if !errors.Is(err, testCase.wantError) {
				t.Fatalf("error = %v, want %v", err, testCase.wantError)
			}
			if testCase.wantError != nil {
				if len(fixture.deletedIDs) != 0 || len(fixture.activations) != 0 {
					t.Fatalf("forbidden action mutated: deleted=%v activated=%v", fixture.deletedIDs, fixture.activations)
				}
				return
			}
			if testCase.activate {
				if len(fixture.activations) != 1 || fixture.activations[0].id != testCase.targetID || !fixture.activations[0].active {
					t.Fatalf("activations = %+v", fixture.activations)
				}
			} else if len(fixture.deletedIDs) != 1 || fixture.deletedIDs[0] != testCase.targetID {
				t.Fatalf("deleted = %v", fixture.deletedIDs)
			}
		})
	}
}

func TestAdminHierarchyEditAndPromotionTable(t *testing.T) {
	roleUser := identity.RoleUser
	roleAdmin := identity.RoleAdmin
	cases := []struct {
		name      string
		actor     string
		targetID  int64
		role      string
		wantError error
	}{
		{"super promotes user", "admin", 3, roleAdmin, nil},
		{"super keeps user role", "admin", 3, roleUser, nil},
		{"super demotes other admin", "admin", 2, roleUser, nil},
		{"super cannot edit self", "admin", 1, roleUser, identity.ErrForbidden},
		{"non-super edits user", "admin2", 3, roleUser, nil},
		{"non-super cannot promote user", "admin2", 3, roleAdmin, identity.ErrForbidden},
		{"non-super cannot edit other admin", "admin2", 4, roleUser, identity.ErrForbidden},
		{"non-super cannot edit self", "admin2", 2, roleUser, identity.ErrForbidden},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newHierarchyFixture()
			role := testCase.role
			_, err := fixture.harness.service.UpdateResidentAs(context.Background(), testCase.actor, testCase.targetID,
				identity.UpdateResidentInput{Role: &role})
			if !errors.Is(err, testCase.wantError) {
				t.Fatalf("error = %v, want %v", err, testCase.wantError)
			}
			if testCase.wantError != nil && fixture.updated != nil {
				t.Fatalf("forbidden edit updated: %+v", fixture.updated)
			}
			if testCase.wantError == nil && fixture.updated == nil {
				t.Fatal("allowed edit did not update")
			}
		})
	}
}

func TestAdminHierarchyCreateTable(t *testing.T) {
	cases := []struct {
		name      string
		actor     string
		role      string
		wantError error
	}{
		{"super creates admin", "admin", identity.RoleAdmin, nil},
		{"super creates user", "admin", identity.RoleUser, nil},
		{"non-super cannot create admin", "admin2", identity.RoleAdmin, identity.ErrForbidden},
		{"non-super creates user", "admin2", identity.RoleUser, nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newHierarchyFixture()
			input := identity.CreateUserInput{
				Name:     "newuser",
				Password: "Xk9!mQ2z",
				Role:     testCase.role,
				FullName: "New User",
				Phone:    "0901234567",
				Email:    "new@example.com",
			}
			_, err := fixture.harness.service.CreateUserAs(context.Background(), testCase.actor, input)
			if !errors.Is(err, testCase.wantError) {
				t.Fatalf("error = %v, want %v", err, testCase.wantError)
			}
			if testCase.wantError != nil && fixture.created != nil {
				t.Fatalf("forbidden create reached repository: %+v", fixture.created)
			}
			if testCase.wantError == nil {
				if fixture.created == nil || fixture.created.Role != testCase.role {
					t.Fatalf("created = %+v", fixture.created)
				}
			}
		})
	}
}

func TestAdminHierarchyBatchTable(t *testing.T) {
	t.Run("non-super batch skips protected ids", func(t *testing.T) {
		fixture := newHierarchyFixture()
		result, err := fixture.harness.service.BatchDeleteUsers(context.Background(), "admin2", []int64{3, 4, 2})
		if err != nil {
			t.Fatalf("batch delete: %v", err)
		}
		if result.DeletedCount != 1 || !equalIDs(result.FailedIDs, []int64{4, 2}) {
			t.Fatalf("result = %+v", result)
		}
		if !equalIDs(fixture.deletedIDs, []int64{3}) {
			t.Fatalf("deleted = %v", fixture.deletedIDs)
		}
	})

	t.Run("super batch skips self", func(t *testing.T) {
		fixture := newHierarchyFixture()
		result, err := fixture.harness.service.BatchActivateUsers(context.Background(), "admin", []int64{3, 2, 1})
		if err != nil {
			t.Fatalf("batch activate: %v", err)
		}
		if result.ActivatedCount != 2 || !equalIDs(result.FailedIDs, []int64{1}) {
			t.Fatalf("result = %+v", result)
		}
		if len(fixture.activations) != 2 {
			t.Fatalf("activations = %+v", fixture.activations)
		}
	})

	t.Run("inactive admin cannot batch", func(t *testing.T) {
		fixture := newHierarchyFixture()
		inactive := fixture.accounts["admin2"]
		inactive.User.Activation = false
		fixture.accounts["admin2"] = inactive
		_, err := fixture.harness.service.BatchDeleteUsers(context.Background(), "admin2", []int64{3})
		if !errors.Is(err, identity.ErrForbidden) {
			t.Fatalf("error = %v", err)
		}
		if len(fixture.deletedIDs) != 0 {
			t.Fatalf("deleted = %v", fixture.deletedIDs)
		}
	})
}

func equalIDs(actual, want []int64) bool {
	if len(actual) != len(want) {
		return false
	}
	for index := range actual {
		if actual[index] != want[index] {
			return false
		}
	}
	return true
}
