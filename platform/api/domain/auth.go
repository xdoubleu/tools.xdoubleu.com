package domain

import "slices"

type Scope int

const (
	AccessScope  Scope = 0
	RefreshScope Scope = 1
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
	// RoleService is a headless machine identity: observability tools only, no
	// app access or user data.
	RoleService Role = "service"
	// RoleAgent is an agent account: it reaches only the apps an admin granted
	// it, read or write, and never acts as a person.
	RoleAgent Role = "agent"
)

type User struct {
	ID        string   `json:"id"`
	Email     string   `json:"email"`
	Role      Role     `json:"role"`
	AppAccess []string `json:"app_access"`
	// WriteAccess is the subset of AppAccess granted at the write level; it
	// binds agents only, since a person's access is always both.
	WriteAccess []string `json:"write_access"`
	// PrincipalID is the person a standing agent acts for; per-user app data
	// resolves to them. Empty for everyone else.
	PrincipalID string `json:"principal_id"`
	HasMFA      bool   `json:"has_mfa"`
	DisplayName string `json:"display_name"`
}

// CanUse reports whether u is in group, the users of an app. Without a group
// there is nothing to get into.
func (u User) CanUse(group string) bool {
	return group != "" &&
		(u.Role == RoleAdmin || slices.Contains(u.AppAccess, group))
}

// CanManage reports whether u is in group, the admins of an app. The old
// sign-in has no such groups, only a role. An agent or app is never one.
func (u User) CanManage(group string) bool {
	return group != "" && (u.Role == RoleAdmin ||
		u.Role == RoleUser && slices.Contains(u.AppAccess, group))
}
