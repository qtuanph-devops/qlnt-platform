package identity

// CanEditUser reports whether current may edit target on the admin user list.
//
// The rule mirrors AdminListUserController:
//   - nobody may edit themselves;
//   - the super admin (username "admin") may edit everyone else;
//   - a regular admin may only edit non-admin accounts.
func CanEditUser(current, target Account) bool {
	if current.User.ID == target.User.ID {
		return false
	}
	if current.User.Name == SuperAdminUsername {
		return true
	}
	return target.User.Role != RoleAdmin
}

// Summary builds the contract UserSummary for one account.
func Summary(target Account, canEdit bool) UserSummary {
	summary := UserSummary{
		ID:               target.User.ID,
		Name:             target.User.Name,
		Role:             target.User.Role,
		Activation:       target.User.Activation,
		CanEdit:          canEdit,
		ApartmentNumbers: make([]string, 0),
	}
	if target.Resident == nil {
		return summary
	}
	summary.FullName = target.Resident.FullName
	summary.Email = target.Resident.Email
	summary.Phone = target.Resident.Phone
	summary.Age = target.Resident.Age
	summary.Status = target.Resident.Status
	summary.ApartmentNumbers = append(summary.ApartmentNumbers, target.Resident.ApartmentNumbers...)
	return summary
}
