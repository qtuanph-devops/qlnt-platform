package identity_test

import (
	"context"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

func TestCanEditUserMatrix(t *testing.T) {
	superAdmin := identity.Account{User: identity.User{ID: 1, Name: "admin", Role: identity.RoleAdmin}}
	otherAdmin := identity.Account{User: identity.User{ID: 2, Name: "admin2", Role: identity.RoleAdmin}}
	regularAdmin := identity.Account{User: identity.User{ID: 3, Name: "moderator", Role: identity.RoleAdmin}}
	user := identity.Account{User: identity.User{ID: 4, Name: "alice", Role: identity.RoleUser}}

	cases := []struct {
		name    string
		current identity.Account
		target  identity.Account
		want    bool
	}{
		{"super admin edits other admin", superAdmin, otherAdmin, true},
		{"super admin edits user", superAdmin, user, true},
		{"super admin cannot edit self", superAdmin, superAdmin, false},
		{"admin cannot edit other admin", regularAdmin, otherAdmin, false},
		{"admin edits user", regularAdmin, user, true},
		{"admin cannot edit self", regularAdmin, regularAdmin, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := identity.CanEditUser(testCase.current, testCase.target); got != testCase.want {
				t.Fatalf("CanEditUser() = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestListUserSummaries(t *testing.T) {
	harness := newHarness()
	superAdmin := accountFixture(1, "admin", identity.RoleAdmin, "admin@gmail.com")
	otherAdmin := accountFixture(2, "admin2", identity.RoleAdmin, "admin2@example.com")
	user := accountFixture(3, "alice", identity.RoleUser, "alice@example.com")
	user.Resident.Phone = stringPtr("0901234567")
	user.Resident.Age = int64Ptr(30)
	user.Resident.Status = stringPtr(identity.StatusThuongTru)

	harness.repo.getByNameFn = func(_ context.Context, name string) (*identity.Account, error) {
		if name == "admin" {
			return &superAdmin, nil
		}
		return nil, identity.ErrNotFound
	}
	harness.repo.listFn = func(context.Context) ([]identity.Account, error) {
		return []identity.Account{superAdmin, otherAdmin, user}, nil
	}

	summaries, err := harness.service.ListUserSummaries(context.Background(), "admin")
	if err != nil {
		t.Fatalf("list summaries: %v", err)
	}
	if len(summaries) != 3 {
		t.Fatalf("summary count = %d", len(summaries))
	}
	if summaries[0].CanEdit || summaries[0].Name != "admin" {
		t.Fatalf("self summary = %+v", summaries[0])
	}
	if !summaries[1].CanEdit {
		t.Fatalf("other admin cannot be edited by super admin: %+v", summaries[1])
	}
	if !summaries[2].CanEdit {
		t.Fatalf("user cannot be edited by super admin: %+v", summaries[2])
	}
	if summaries[2].FullName != "Resident alice" || summaries[2].Email != "alice@example.com" {
		t.Fatalf("resident fields = %+v", summaries[2])
	}
	if summaries[2].Phone == nil || *summaries[2].Phone != "0901234567" {
		t.Fatalf("phone = %v", summaries[2].Phone)
	}
	if summaries[2].Age == nil || *summaries[2].Age != 30 {
		t.Fatalf("age = %v", summaries[2].Age)
	}
	if summaries[2].Status == nil || *summaries[2].Status != identity.StatusThuongTru {
		t.Fatalf("status = %v", summaries[2].Status)
	}
	if len(summaries[2].ApartmentNumbers) != 1 || summaries[2].ApartmentNumbers[0] != "A101" {
		t.Fatalf("apartments = %v", summaries[2].ApartmentNumbers)
	}

	harness.repo.getByNameFn = func(_ context.Context, name string) (*identity.Account, error) {
		current := accountFixture(4, "moderator", identity.RoleAdmin, "moderator@example.com")
		return &current, nil
	}
	summaries, err = harness.service.ListUserSummaries(context.Background(), "moderator")
	if err != nil {
		t.Fatalf("list summaries as admin: %v", err)
	}
	if summaries[1].CanEdit {
		t.Fatal("regular admin may edit another admin")
	}
	if !summaries[2].CanEdit {
		t.Fatal("regular admin may not edit a user")
	}
}

func stringPtr(value string) *string {
	return &value
}
