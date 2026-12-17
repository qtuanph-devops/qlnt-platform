package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// adminActor loads the authenticated administrator and rejects missing,
// inactive or non-admin actors even if the transport layer already checked the
// token role.
func (s *Service) adminActor(ctx context.Context, actor string) (*Account, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return nil, ErrForbidden
	}
	account, err := s.repository.GetAccountByUsername(ctx, actor)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrForbidden
		}
		return nil, fmt.Errorf("load acting admin: %w", err)
	}
	if account.User.Role != RoleAdmin || !account.User.Activation {
		return nil, ErrForbidden
	}
	return account, nil
}

// requireEditable loads both sides of a management action and applies the
// shared CanEditUser rule.
func (s *Service) requireEditable(ctx context.Context, actor string, targetID int64) (*Account, *Account, error) {
	current, err := s.adminActor(ctx, actor)
	if err != nil {
		return nil, nil, err
	}
	target, err := s.GetAccountByID(ctx, targetID)
	if err != nil {
		return nil, nil, err
	}
	if !CanEditUser(*current, *target) {
		return nil, nil, ErrForbidden
	}
	return current, target, nil
}

// CreateUserAs creates a user on behalf of an authenticated admin. Only the
// super admin may create another ADMIN account.
func (s *Service) CreateUserAs(ctx context.Context, actor string, input CreateUserInput) (*Account, error) {
	current, err := s.adminActor(ctx, actor)
	if err != nil {
		return nil, err
	}
	role := strings.TrimSpace(input.Role)
	if role == "" {
		role = RoleUser
	}
	if role == RoleAdmin && current.User.Name != SuperAdminUsername {
		return nil, ErrForbidden
	}
	input.Role = role
	return s.CreateUser(ctx, input)
}

// UpdateResidentAs edits a resident on behalf of an authenticated admin and
// prevents a non-super admin from promoting any account to ADMIN.
func (s *Service) UpdateResidentAs(ctx context.Context, actor string, id int64, input UpdateResidentInput) (*Account, error) {
	current, _, err := s.requireEditable(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if !roleChangeAllowed(*current, input.Role) {
		return nil, ErrForbidden
	}
	return s.UpdateResident(ctx, id, input)
}

// UpdateUserAs applies the full internal update on behalf of an authenticated
// admin while preserving the same hierarchy and promotion rules as the public
// edit endpoint.
func (s *Service) UpdateUserAs(ctx context.Context, actor string, id int64, input UpdateUserInput) (*Account, error) {
	current, _, err := s.requireEditable(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if !roleChangeAllowed(*current, input.Role) {
		return nil, ErrForbidden
	}
	return s.UpdateUser(ctx, id, input)
}

func roleChangeAllowed(current Account, role *string) bool {
	if role == nil {
		return true
	}
	requested := strings.ToUpper(strings.TrimSpace(*role))
	return requested != RoleAdmin || current.User.Name == SuperAdminUsername
}

// DeleteOwnedUserAs deletes a public account after the canEdit check.
func (s *Service) DeleteOwnedUserAs(ctx context.Context, actor string, id int64) error {
	if _, _, err := s.requireEditable(ctx, actor, id); err != nil {
		return err
	}
	return s.DeleteOwnedUser(ctx, id)
}

// SetActivationAs changes activation after the canEdit check.
func (s *Service) SetActivationAs(ctx context.Context, actor string, id int64, active bool) error {
	if _, _, err := s.requireEditable(ctx, actor, id); err != nil {
		return err
	}
	return s.SetActivation(ctx, id, active)
}

// BatchDeleteUsers deletes every editable id and reports forbidden or missing
// ids as failures instead of violating the hierarchy for part of the batch.
func (s *Service) BatchDeleteUsers(ctx context.Context, actor string, ids []int64) (BatchDeleteResult, error) {
	result := BatchDeleteResult{FailedIDs: make([]int64, 0)}
	current, err := s.adminActor(ctx, actor)
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		target, err := s.GetAccountByID(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				result.FailedIDs = append(result.FailedIDs, id)
				continue
			}
			return result, err
		}
		if !CanEditUser(*current, *target) {
			result.FailedIDs = append(result.FailedIDs, id)
			continue
		}
		if err := s.DeleteOwnedUser(ctx, id); err != nil {
			if errors.Is(err, ErrNotFound) {
				result.FailedIDs = append(result.FailedIDs, id)
				continue
			}
			return result, err
		}
		result.DeletedCount++
	}
	result.Success = len(result.FailedIDs) == 0
	return result, nil
}

// BatchActivateUsers activates every editable id and reports forbidden or
// missing ids as failures.
func (s *Service) BatchActivateUsers(ctx context.Context, actor string, ids []int64) (BatchActivateResult, error) {
	result := BatchActivateResult{FailedIDs: make([]int64, 0)}
	current, err := s.adminActor(ctx, actor)
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		target, err := s.GetAccountByID(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				result.FailedIDs = append(result.FailedIDs, id)
				continue
			}
			return result, err
		}
		if !CanEditUser(*current, *target) {
			result.FailedIDs = append(result.FailedIDs, id)
			continue
		}
		if err := s.SetActivation(ctx, id, true); err != nil {
			if errors.Is(err, ErrNotFound) {
				result.FailedIDs = append(result.FailedIDs, id)
				continue
			}
			return result, err
		}
		result.ActivatedCount++
	}
	result.Success = result.ActivatedCount > 0
	return result, nil
}
