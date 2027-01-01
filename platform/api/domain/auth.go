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

// Caller is the shared access model of a signed-in person: the app's own ID
// for them, their held groups and whether they are an instance admin.
type Caller struct {
	UserID string
	Groups []string
	Admin  bool
}

type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  Role   `json:"role"`
	// Groups are the Pocket ID groups of the person a request acts for,
	// including those an admin group implies.
	Groups []string `json:"groups"`
	// AppAccess is the apps an agent may read; people have app access through
	// their groups.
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

// Caller returns the shared access model for the signed-in user.
func (u User) Caller() Caller {
	return Caller{UserID: u.ID, Groups: u.Groups, Admin: u.Role == RoleAdmin}
}

// CanUse reports whether u is in group, the users of an app. Without a group
// there is nothing to get into.
func (u User) CanUse(group string) bool {
	return group != "" &&
		(u.Role == RoleAdmin || slices.Contains(u.Groups, group))
}

// CanManage reports whether u is in group, the admins of an app. An agent or
// app is never one.
func (u User) CanManage(group string) bool {
	return group != "" && (u.Role == RoleAdmin ||
		u.Role == RoleUser && slices.Contains(u.Groups, group))
}

// CanAccess reports whether u may use appName: by their groups for a person,
// or by an explicit grant for an agent.
func (u User) CanAccess(appName string) bool {
	if appName == "" {
		return false
	}
	switch u.Role {
	case RoleAdmin:
		return true
	case RoleAgent:
		return slices.Contains(u.AppAccess, appName)
	case RoleUser, RoleService:
		return slices.Contains(u.Groups, appName)
	}
	return false
}

// CanWrite reports whether u may change appName: people can change every app
// they can use, agents need the write grant.
func (u User) CanWrite(appName string) bool {
	if appName == "" {
		return false
	}
	if u.Role == RoleAgent {
		return slices.Contains(u.WriteAccess, appName)
	}
	return u.CanAccess(appName)
}
