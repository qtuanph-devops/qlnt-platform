package handler

import (
	"fmt"
	"strconv"
	"strings"

	identity "github.com/qtuanph-devops/qlnt-platform/services/identity/internal/domain"
)

type loginRequest struct {
	Name     *string `json:"name"`
	Username *string `json:"username"`
	Email    *string `json:"email"`
	Password string  `json:"password"`
}

type registerRequest struct {
	Name             string   `json:"name"`
	Password         string   `json:"password"`
	FullName         string   `json:"fullName"`
	Age              *int64   `json:"age"`
	Phone            string   `json:"phone"`
	Email            string   `json:"email"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
}

type verifyOTPRequest struct {
	OTP string `json:"otp"`
}

type forgotPasswordRequest struct {
	Username string `json:"username"`
}

type resetPasswordRequest struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	OTP         string `json:"otp"`
	NewPassword string `json:"newPassword"`
}

type changePasswordRequest struct {
	UserID      flexibleID `json:"userId"`
	OldPassword string     `json:"oldPassword"`
	NewPassword string     `json:"newPassword"`
}

type manualUserRequest struct {
	Name             string   `json:"name"`
	Password         string   `json:"password"`
	Role             string   `json:"role"`
	FullName         string   `json:"fullName"`
	Age              *int64   `json:"age"`
	Phone            string   `json:"phone"`
	Email            string   `json:"email"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Status           *string  `json:"status"`
}

type residentUpdateRequest struct {
	FullName         *string   `json:"fullName"`
	Age              *int64    `json:"age"`
	Phone            *string   `json:"phone"`
	Role             *string   `json:"role"`
	ApartmentNumbers *[]string `json:"apartmentNumbers"`
	Status           *string   `json:"status"`
}

type batchRequest struct {
	IDs []int64 `json:"ids"`
}

type internalUserRequest struct {
	Name             *string   `json:"name"`
	Password         *string   `json:"password"`
	Role             *string   `json:"role"`
	Activation       *bool     `json:"activation"`
	FullName         *string   `json:"fullName"`
	Age              *int64    `json:"age"`
	Phone            *string   `json:"phone"`
	Email            *string   `json:"email"`
	ApartmentNumbers *[]string `json:"apartmentNumbers"`
	Status           *string   `json:"status"`
}

type residentResponse struct {
	ID               int64    `json:"id"`
	FullName         string   `json:"fullName"`
	Email            string   `json:"email"`
	Phone            *string  `json:"phone"`
	Age              *int64   `json:"age"`
	Gender           *string  `json:"gender"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Role             string   `json:"role"`
	Status           *string  `json:"status"`
}

type residentDTO struct {
	FullName         string   `json:"fullName"`
	Age              *int64   `json:"age"`
	Phone            *string  `json:"phone"`
	Role             string   `json:"role"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Status           *string  `json:"status"`
}

type userSummaryResponse struct {
	ID               int64    `json:"id"`
	Name             string   `json:"name"`
	Role             string   `json:"role"`
	Activation       bool     `json:"activation"`
	CanEdit          bool     `json:"canEdit"`
	FullName         string   `json:"fullName"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Email            string   `json:"email"`
	Phone            *string  `json:"phone"`
	Age              *int64   `json:"age"`
	Status           *string  `json:"status"`
}

type internalAccountResponse struct {
	ID          int64             `json:"id"`
	Name        string            `json:"name"`
	Role        string            `json:"role"`
	Activation  bool              `json:"activation"`
	ResidentID  *int64            `json:"residentId"`
	DateCreated string            `json:"dateCreated"`
	Resident    *residentResponse `json:"resident"`
}

type internalResidentResponse struct {
	ID               int64    `json:"id"`
	FullName         string   `json:"fullName"`
	Email            string   `json:"email"`
	Phone            *string  `json:"phone"`
	Age              *int64   `json:"age"`
	Gender           *string  `json:"gender"`
	ApartmentNumbers []string `json:"apartmentNumbers"`
	Role             string   `json:"role"`
	Status           *string  `json:"status"`
	Username         *string  `json:"username"`
	Activation       *bool    `json:"activation"`
}

// flexibleID accepts both JSON numbers and numeric strings. The core admin
// change-password endpoint decoded userId from a string map while the user
// endpoint used a Long, so both shapes must work.
type flexibleID int64

// UnmarshalJSON implements json.Unmarshaler.
func (f *flexibleID) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		*f = 0
		return nil
	}
	raw = strings.Trim(raw, `"`)
	if raw == "" {
		*f = 0
		return nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid id %q: %w", raw, err)
	}
	*f = flexibleID(value)
	return nil
}

func (r registerRequest) input() identity.RegistrationInput {
	return identity.RegistrationInput{
		Name:             r.Name,
		Password:         r.Password,
		FullName:         r.FullName,
		Age:              r.Age,
		Phone:            r.Phone,
		Email:            r.Email,
		ApartmentNumbers: r.ApartmentNumbers,
	}
}

func (r manualUserRequest) input() identity.CreateUserInput {
	return identity.CreateUserInput{
		Name:             r.Name,
		Password:         r.Password,
		Role:             r.Role,
		FullName:         r.FullName,
		Age:              r.Age,
		Phone:            r.Phone,
		Email:            r.Email,
		ApartmentNumbers: r.ApartmentNumbers,
		Status:           r.Status,
	}
}

func (r residentUpdateRequest) input() identity.UpdateResidentInput {
	return identity.UpdateResidentInput{
		Role:             r.Role,
		FullName:         r.FullName,
		Age:              r.Age,
		Phone:            r.Phone,
		ApartmentNumbers: r.ApartmentNumbers,
		Status:           r.Status,
	}
}

func (r internalUserRequest) createInput() identity.CreateUserInput {
	return identity.CreateUserInput{
		Name:             valueOrEmpty(r.Name),
		Password:         valueOrEmpty(r.Password),
		Role:             valueOrEmpty(r.Role),
		Activation:       r.Activation,
		FullName:         valueOrEmpty(r.FullName),
		Age:              r.Age,
		Phone:            valueOrEmpty(r.Phone),
		Email:            valueOrEmpty(r.Email),
		ApartmentNumbers: valueOrEmptyStrings(r.ApartmentNumbers),
		Status:           r.Status,
	}
}

func (r internalUserRequest) updateInput() identity.UpdateUserInput {
	return identity.UpdateUserInput{
		Name:             r.Name,
		Password:         r.Password,
		Role:             r.Role,
		Activation:       r.Activation,
		FullName:         r.FullName,
		Age:              r.Age,
		Phone:            r.Phone,
		Email:            r.Email,
		ApartmentNumbers: r.ApartmentNumbers,
		Status:           r.Status,
	}
}

func toResidentResponse(resident *identity.Resident) *residentResponse {
	if resident == nil {
		return nil
	}
	return &residentResponse{
		ID:               resident.ID,
		FullName:         resident.FullName,
		Email:            resident.Email,
		Phone:            resident.Phone,
		Age:              resident.Age,
		Gender:           resident.Gender,
		ApartmentNumbers: nonNilStrings(resident.ApartmentNumbers),
		Role:             resident.Role,
		Status:           resident.Status,
	}
}

func toResidentDTO(account *identity.Account) residentDTO {
	dto := residentDTO{
		Role:             account.User.Role,
		ApartmentNumbers: make([]string, 0),
	}
	if account.Resident == nil {
		return dto
	}
	dto.FullName = account.Resident.FullName
	dto.Age = account.Resident.Age
	dto.Phone = account.Resident.Phone
	dto.ApartmentNumbers = nonNilStrings(account.Resident.ApartmentNumbers)
	dto.Status = account.Resident.Status
	return dto
}

func toUserSummaryResponses(summaries []identity.UserSummary) []userSummaryResponse {
	items := make([]userSummaryResponse, 0, len(summaries))
	for _, summary := range summaries {
		items = append(items, userSummaryResponse{
			ID:               summary.ID,
			Name:             summary.Name,
			Role:             summary.Role,
			Activation:       summary.Activation,
			CanEdit:          summary.CanEdit,
			FullName:         summary.FullName,
			ApartmentNumbers: nonNilStrings(summary.ApartmentNumbers),
			Email:            summary.Email,
			Phone:            summary.Phone,
			Age:              summary.Age,
			Status:           summary.Status,
		})
	}
	return items
}

func toInternalAccountResponse(account *identity.Account) internalAccountResponse {
	return internalAccountResponse{
		ID:          account.User.ID,
		Name:        account.User.Name,
		Role:        account.User.Role,
		Activation:  account.User.Activation,
		ResidentID:  account.User.ResidentID,
		DateCreated: account.User.DateCreated,
		Resident:    toResidentResponse(account.Resident),
	}
}

func toInternalAccountResponses(accounts []identity.Account) []internalAccountResponse {
	items := make([]internalAccountResponse, 0, len(accounts))
	for index := range accounts {
		items = append(items, toInternalAccountResponse(&accounts[index]))
	}
	return items
}

func toInternalResidentResponse(item identity.ResidentWithUser) internalResidentResponse {
	return internalResidentResponse{
		ID:               item.Resident.ID,
		FullName:         item.Resident.FullName,
		Email:            item.Resident.Email,
		Phone:            item.Resident.Phone,
		Age:              item.Resident.Age,
		Gender:           item.Resident.Gender,
		ApartmentNumbers: nonNilStrings(item.Resident.ApartmentNumbers),
		Role:             item.Resident.Role,
		Status:           item.Resident.Status,
		Username:         item.Username,
		Activation:       item.Activation,
	}
}

func toInternalResidentResponses(items []identity.ResidentWithUser) []internalResidentResponse {
	responses := make([]internalResidentResponse, 0, len(items))
	for _, item := range items {
		responses = append(responses, toInternalResidentResponse(item))
	}
	return responses
}

func toResidentResponses(residents []identity.Resident) []residentResponse {
	responses := make([]residentResponse, 0, len(residents))
	for index := range residents {
		response := toResidentResponse(&residents[index])
		if response != nil {
			responses = append(responses, *response)
		}
	}
	return responses
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return make([]string, 0)
	}
	return values
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func valueOrEmptyStrings(values *[]string) []string {
	if values == nil {
		return make([]string, 0)
	}
	return *values
}
