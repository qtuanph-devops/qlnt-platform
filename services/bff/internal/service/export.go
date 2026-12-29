package service

import (
	"context"
	"sort"

	"github.com/qtuanph-devops/qlnt-platform/services/bff/internal/model"
)

// ExportUsers builds the rows of the users XLSX export from Identity users and
// residents.
func (s *Service) ExportUsers(ctx context.Context) ([]ExportRow, error) {
	users, err := s.identity.ListUsers(ctx)
	if err != nil {
		return nil, err
	}

	residentIDs := make([]int64, 0, len(users))
	for _, user := range users {
		if user.Resident != nil && user.Resident.ID > 0 {
			continue
		}
		if user.ResidentID != nil && *user.ResidentID > 0 {
			residentIDs = append(residentIDs, *user.ResidentID)
		}
	}
	residents, err := s.identity.BatchGetResidents(ctx, uniqueInt64(residentIDs))
	if err != nil {
		return nil, err
	}
	residentsByID := make(map[int64]model.Resident, len(residents))
	for _, resident := range residents {
		residentsByID[resident.ID] = resident
	}

	rows := make([]ExportRow, 0, len(users))
	for _, user := range users {
		row := ExportRow{
			ID:         user.ID,
			Name:       user.Name,
			Role:       user.Role,
			Activation: user.Activation,
		}
		var resident model.Resident
		if user.Resident != nil && user.Resident.ID > 0 {
			resident = *user.Resident
		} else if user.ResidentID != nil {
			resident = residentsByID[*user.ResidentID]
		}
		row.FullName = resident.FullName
		row.Email = resident.Email
		row.Age = resident.Age
		row.ApartmentNumbers = resident.ApartmentNumbers
		row.Status = resident.Status
		if resident.Phone != nil {
			row.Phone = *resident.Phone
		}
		rows = append(rows, row)
	}

	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows, nil
}

func uniqueInt64(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
