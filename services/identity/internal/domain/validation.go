package identity

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-playground/validator/v10"
)

const (
	passwordMinLength = 8
	passwordMaxLength = 16
	sequenceLength    = 5
)

var (
	fieldValidator  = validator.New()
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,64}$`)
)

// ValidationErrors maps a request field to its first message, matching the
// core BindingResult map shape.
type ValidationErrors map[string]string

// Error renders a deterministic, log-friendly summary.
func (v ValidationErrors) Error() string {
	if len(v) == 0 {
		return "validation failed"
	}
	fields := make([]string, 0, len(v))
	for field := range v {
		fields = append(fields, field)
	}
	sort.Strings(fields)

	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, field+": "+v[field])
	}
	return strings.Join(parts, "; ")
}

// Add records the first error for a field.
func (v ValidationErrors) Add(field, message string) {
	if _, exists := v[field]; !exists {
		v[field] = message
	}
}

// PasswordPolicyError lists every violated password rule.
type PasswordPolicyError struct {
	Problems []string
}

// Error joins the violated rules with newlines, like the core passay template.
func (e *PasswordPolicyError) Error() string {
	return strings.Join(e.Problems, "\n")
}

// PasswordProblems returns the passay-equivalent violations of the core
// ValidPassword constraint.
func PasswordProblems(password string) []string {
	problems := make([]string, 0, 8)

	length := utf8.RuneCountInString(password)
	if length < passwordMinLength || length > passwordMaxLength {
		problems = append(problems, "password must be between 8 and 16 characters")
	}

	var hasUpper, hasLower, hasDigit, hasSpecial, hasWhitespace bool
	for _, char := range password {
		switch {
		case unicode.IsSpace(char):
			hasWhitespace = true
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsDigit(char):
			hasDigit = true
		default:
			hasSpecial = true
		}
	}
	if !hasUpper {
		problems = append(problems, "password must contain at least one uppercase letter")
	}
	if !hasLower {
		problems = append(problems, "password must contain at least one lowercase letter")
	}
	if !hasDigit {
		problems = append(problems, "password must contain at least one digit")
	}
	if !hasSpecial {
		problems = append(problems, "password must contain at least one special character")
	}
	if hasWhitespace {
		problems = append(problems, "password must not contain whitespace")
	}
	if hasSequence(password, isLetterRune, sequenceLength) {
		problems = append(problems, "password must not contain an alphabetical sequence of 5 or more characters")
	}
	if hasSequence(password, isDigitRune, sequenceLength) {
		problems = append(problems, "password must not contain a numerical sequence of 5 or more characters")
	}
	return problems
}

// CheckPassword returns a PasswordPolicyError when the password is invalid.
func CheckPassword(password string) error {
	problems := PasswordProblems(password)
	if len(problems) == 0 {
		return nil
	}
	return &PasswordPolicyError{Problems: problems}
}

// NormalizeEmail trims and lowercases an address so uniqueness stays
// case-insensitive even though the column is plain TEXT UNIQUE.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// NormalizeApartmentNumbers trims, drops repeats and reports a blank entry.
func NormalizeApartmentNumbers(values []string) ([]string, bool) {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			return nil, false
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}
	return result, true
}

// ValidateRegistrationInput validates the UserDTO shape.
func ValidateRegistrationInput(input RegistrationInput) ValidationErrors {
	errs := ValidationErrors{}
	validateUsername(errs, input.Name, "Name is required")
	validatePassword(errs, "password", input.Password)
	validateRequired(errs, "fullName", input.FullName, "Full name is required")
	validateAge(errs, input.Age, "Age must be at least 1", "Age must be less than or equal to 120")
	if strings.TrimSpace(input.Phone) == "" {
		errs.Add("phone", "Phone is required")
	} else {
		validatePhone(errs, "phone", input.Phone)
	}
	validateEmailField(errs, "email", input.Email, true)
	if _, ok := NormalizeApartmentNumbers(input.ApartmentNumbers); !ok {
		errs.Add("apartmentNumbers", "Apartment numbers must not be blank")
	}
	return errs
}

// ValidateCreateUserInput validates ManualUserDTO. Empty role means USER.
func ValidateCreateUserInput(input CreateUserInput) ValidationErrors {
	errs := ValidationErrors{}
	validateUsername(errs, input.Name, "Name is required")
	validatePassword(errs, "password", input.Password)
	validateOptionalRole(errs, input.Role)
	validateRequired(errs, "fullName", input.FullName, "Full name is required")
	validateAge(errs, input.Age, "Age must be at least 1", "Age must be less than or equal to 120")
	if strings.TrimSpace(input.Phone) != "" {
		validatePhone(errs, "phone", input.Phone)
	}
	validateEmailField(errs, "email", input.Email, true)
	if input.Status != nil && strings.TrimSpace(*input.Status) != "" && !IsValidResidentStatus(strings.TrimSpace(*input.Status)) {
		errs.Add("status", "Status must be THUONGTRU, TAMTRU, or TAMVANG")
	}
	if _, ok := NormalizeApartmentNumbers(input.ApartmentNumbers); !ok {
		errs.Add("apartmentNumbers", "Apartment numbers must not be blank")
	}
	return errs
}

// ValidateUpdateResidentInput validates ResidentDTO. All fields are optional.
func ValidateUpdateResidentInput(input UpdateResidentInput) ValidationErrors {
	errs := ValidationErrors{}
	if input.Role != nil {
		validateOptionalRole(errs, *input.Role)
	}
	if input.FullName != nil {
		validateRequired(errs, "fullName", *input.FullName, "Full name is required")
	}
	validateAge(errs, input.Age, "Age must be at least 1", "Age must be less than or equal to 120")
	if input.Phone != nil && strings.TrimSpace(*input.Phone) != "" {
		validatePhone(errs, "phone", *input.Phone)
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != "" && !IsValidResidentStatus(status) {
			errs.Add("status", "Status must be THUONGTRU, TAMTRU, or TAMVANG")
		}
	}
	if input.ApartmentNumbers != nil {
		if _, ok := NormalizeApartmentNumbers(*input.ApartmentNumbers); !ok {
			errs.Add("apartmentNumbers", "Apartment numbers must not be blank")
		}
	}
	return errs
}

// ValidateUpdateUserInput validates the full internal update payload.
func ValidateUpdateUserInput(input UpdateUserInput) ValidationErrors {
	errs := ValidationErrors{}
	if input.Name != nil {
		validateUsername(errs, *input.Name, "Name is required")
	}
	if input.Password != nil && *input.Password != "" {
		validatePassword(errs, "password", *input.Password)
	}
	if input.Role != nil {
		validateOptionalRole(errs, *input.Role)
	}
	if input.FullName != nil {
		validateRequired(errs, "fullName", *input.FullName, "Full name is required")
	}
	validateAge(errs, input.Age, "Age must be at least 1", "Age must be less than or equal to 120")
	if input.Phone != nil && strings.TrimSpace(*input.Phone) != "" {
		validatePhone(errs, "phone", *input.Phone)
	}
	if input.Email != nil {
		validateEmailField(errs, "email", *input.Email, true)
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != "" && !IsValidResidentStatus(status) {
			errs.Add("status", "Status must be THUONGTRU, TAMTRU, or TAMVANG")
		}
	}
	if input.ApartmentNumbers != nil {
		if _, ok := NormalizeApartmentNumbers(*input.ApartmentNumbers); !ok {
			errs.Add("apartmentNumbers", "Apartment numbers must not be blank")
		}
	}
	return errs
}

func validateRequired(errs ValidationErrors, field, value, message string) {
	if strings.TrimSpace(value) == "" {
		errs.Add(field, message)
	}
}

func validateUsername(errs ValidationErrors, value, requiredMessage string) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		errs.Add("name", requiredMessage)
		return
	}
	if !usernamePattern.MatchString(trimmed) {
		errs.Add("name", "Name must be 3-64 characters and use only letters, digits, dot, underscore or hyphen")
	}
}

func validatePassword(errs ValidationErrors, field, password string) {
	if password == "" {
		errs.Add(field, "Password must be at least 8 characters")
		return
	}
	if err := CheckPassword(password); err != nil {
		errs.Add(field, err.Error())
	}
}

func validateOptionalRole(errs ValidationErrors, role string) {
	trimmed := strings.TrimSpace(role)
	if trimmed == "" {
		return
	}
	if !IsValidRole(trimmed) {
		errs.Add("role", "Role must be ADMIN or USER")
	}
}

func validateAge(errs ValidationErrors, age *int64, minMessage, maxMessage string) {
	if age == nil {
		return
	}
	if *age < 1 {
		errs.Add("age", minMessage)
		return
	}
	if *age > 120 {
		errs.Add("age", maxMessage)
	}
}

func validatePhone(errs ValidationErrors, field, phone string) {
	if err := fieldValidator.Var(strings.TrimSpace(phone), "len=10,numeric"); err != nil {
		errs.Add(field, "Phone must be 10 digits")
	}
}

func validateEmailField(errs ValidationErrors, field, email string, required bool) {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		if required {
			errs.Add(field, "Email is required")
		}
		return
	}
	if !isValidEmail(trimmed) {
		errs.Add(field, "Email should be valid")
	}
}

func isValidEmail(value string) bool {
	if strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	return fieldValidator.Var(value, "email") == nil
}

func isLetterRune(char rune) bool {
	return (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
}

func isDigitRune(char rune) bool {
	return char >= '0' && char <= '9'
}

// hasSequence reports whether password contains a run of at least length
// characters that ascend or descend by one. Wrapping (z -> a) is not a
// sequence, matching IllegalSequenceRule(..., wrap=false).
func hasSequence(password string, allowed func(rune) bool, length int) bool {
	runes := []rune(password)
	if len(runes) < length {
		return false
	}

	ascending := 1
	descending := 1
	for i := 1; i < len(runes); i++ {
		previous := unicode.ToLower(runes[i-1])
		current := unicode.ToLower(runes[i])
		if !allowed(previous) || !allowed(current) {
			ascending, descending = 1, 1
			continue
		}

		switch current - previous {
		case 1:
			ascending++
			descending = 1
		case -1:
			descending++
			ascending = 1
		default:
			ascending, descending = 1, 1
		}
		if ascending >= length || descending >= length {
			return true
		}
	}
	return false
}
