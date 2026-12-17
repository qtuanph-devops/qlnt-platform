package identity_test

import (
	"errors"
	"strings"
	"testing"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

func TestPasswordPolicy(t *testing.T) {
	cases := []struct {
		name     string
		password string
		want     string
	}{
		{"valid", "Xk9!mQ2z", ""},
		{"too short", "Ab1!", "between 8 and 16"},
		{"too long", "Xk9!mQ2zAb3#rT5vw", "between 8 and 16"},
		{"missing uppercase", "xk9!mq2z", "uppercase"},
		{"missing lowercase", "XK9!MQ2Z", "lowercase"},
		{"missing digit", "Xk!mQzab", "digit"},
		{"missing special", "Xk9mQ2za", "special"},
		{"whitespace", "Xk9! mQ2", "whitespace"},
		{"alphabetical sequence", "Xabcde9!", "alphabetical sequence"},
		{"numerical sequence", "Xk12345!", "numerical sequence"},
		{"descending sequence", "Xedcba9!", "alphabetical sequence"},
		{"no wrap sequence", "Xzabcd9!", ""},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			problems := identity.PasswordProblems(testCase.password)
			if testCase.want == "" {
				if len(problems) != 0 {
					t.Fatalf("problems = %v", problems)
				}
				if err := identity.CheckPassword(testCase.password); err != nil {
					t.Fatalf("CheckPassword = %v", err)
				}
				return
			}
			if len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), testCase.want) {
				t.Fatalf("problems = %v, want %q", problems, testCase.want)
			}
		})
	}
}

func TestValidateRegistrationInput(t *testing.T) {
	valid := validRegistrationInput()
	if errs := identity.ValidateRegistrationInput(valid); len(errs) != 0 {
		t.Fatalf("valid input errors = %v", errs)
	}

	invalid := identity.RegistrationInput{}
	errs := identity.ValidateRegistrationInput(invalid)
	for _, field := range []string{"name", "password", "fullName", "phone", "email"} {
		if errs[field] == "" {
			t.Fatalf("missing %s error: %v", field, errs)
		}
	}

	badAge := valid
	badAge.Age = int64Ptr(0)
	if errs := identity.ValidateRegistrationInput(badAge); !strings.Contains(errs["age"], "at least 1") {
		t.Fatalf("age error = %v", errs)
	}
	badAge.Age = int64Ptr(121)
	if errs := identity.ValidateRegistrationInput(badAge); !strings.Contains(errs["age"], "120") {
		t.Fatalf("age error = %v", errs)
	}

	badPhone := valid
	badPhone.Phone = "123"
	if errs := identity.ValidateRegistrationInput(badPhone); errs["phone"] != "Phone must be 10 digits" {
		t.Fatalf("phone error = %v", errs)
	}

	badEmail := valid
	badEmail.Email = "not-an-email"
	if errs := identity.ValidateRegistrationInput(badEmail); errs["email"] != "Email should be valid" {
		t.Fatalf("email error = %v", errs)
	}

	badApartment := valid
	badApartment.ApartmentNumbers = []string{"A101", " "}
	if errs := identity.ValidateRegistrationInput(badApartment); errs["apartmentNumbers"] == "" {
		t.Fatalf("apartment error = %v", errs)
	}

	weakPassword := valid
	weakPassword.Password = "weak"
	if errs := identity.ValidateRegistrationInput(weakPassword); errs["password"] == "" {
		t.Fatalf("password error = %v", errs)
	}
}

func TestValidateCreateUserInput(t *testing.T) {
	valid := identity.CreateUserInput{
		Name:     "bob",
		Password: "Xk9!mQ2z",
		FullName: "Bob Tran",
		Phone:    "0901234567",
		Email:    "bob@example.com",
	}
	if errs := identity.ValidateCreateUserInput(valid); len(errs) != 0 {
		t.Fatalf("valid errors = %v", errs)
	}

	emptyRole := valid
	emptyRole.Role = ""
	if errs := identity.ValidateCreateUserInput(emptyRole); len(errs) != 0 {
		t.Fatalf("empty role errors = %v", errs)
	}

	badRole := valid
	badRole.Role = "RESIDENT"
	if errs := identity.ValidateCreateUserInput(badRole); errs["role"] != "Role must be ADMIN or USER" {
		t.Fatalf("role error = %v", errs)
	}

	badStatus := valid
	status := "UNKNOWN"
	badStatus.Status = &status
	if errs := identity.ValidateCreateUserInput(badStatus); errs["status"] == "" {
		t.Fatalf("status error = %v", errs)
	}

	missing := identity.CreateUserInput{Name: "bob", Password: "Xk9!mQ2z"}
	errs := identity.ValidateCreateUserInput(missing)
	if errs["fullName"] == "" || errs["email"] == "" {
		t.Fatalf("missing errors = %v", errs)
	}
}

func TestValidateUpdateInputs(t *testing.T) {
	role := "ROOT"
	blank := "  "
	status := "BAD"
	age := int64(0)
	apartments := []string{""}

	residentErrs := identity.ValidateUpdateResidentInput(identity.UpdateResidentInput{
		Role:             &role,
		FullName:         &blank,
		Age:              &age,
		Status:           &status,
		ApartmentNumbers: &apartments,
	})
	for _, field := range []string{"role", "fullName", "age", "status", "apartmentNumbers"} {
		if residentErrs[field] == "" {
			t.Fatalf("missing %s error: %v", field, residentErrs)
		}
	}

	emptyPassword := ""
	validUpdate := identity.UpdateUserInput{Password: &emptyPassword}
	if errs := identity.ValidateUpdateUserInput(validUpdate); len(errs) != 0 {
		t.Fatalf("empty password should mean unchanged: %v", errs)
	}

	weak := "weak"
	weakUpdate := identity.UpdateUserInput{Password: &weak, Role: &role}
	errs := identity.ValidateUpdateUserInput(weakUpdate)
	if errs["password"] == "" || errs["role"] == "" {
		t.Fatalf("update errors = %v", errs)
	}
}

func TestPasswordPolicyErrorType(t *testing.T) {
	err := identity.CheckPassword("weak")
	var policy *identity.PasswordPolicyError
	if !errors.As(err, &policy) {
		t.Fatalf("error type = %T", err)
	}
	if len(policy.Problems) == 0 {
		t.Fatal("no problems")
	}
}

func TestUsernameValidation(t *testing.T) {
	valid := []string{"abc", "a.b_c-d", "Admin123"}
	for _, name := range valid {
		input := identity.CreateUserInput{
			Name:     name,
			Password: "Xk9!mQ2z",
			FullName: "Valid User",
			Email:    "valid@example.com",
		}
		if errs := identity.ValidateCreateUserInput(input); errs["name"] != "" {
			t.Fatalf("%q rejected: %v", name, errs)
		}
	}

	invalid := []string{"ab", "a/b", "a b", "a@b", strings.Repeat("a", 65)}
	for _, name := range invalid {
		input := identity.CreateUserInput{
			Name:     name,
			Password: "Xk9!mQ2z",
			FullName: "Invalid User",
			Email:    "invalid@example.com",
		}
		if errs := identity.ValidateCreateUserInput(input); errs["name"] == "" {
			t.Fatalf("%q accepted", name)
		}
		inputUpdate := name
		if errs := identity.ValidateUpdateUserInput(identity.UpdateUserInput{Name: &inputUpdate}); errs["name"] == "" {
			t.Fatalf("update %q accepted", name)
		}
	}
}
