package domain

import "slices"

type Scope int

const (
	AccessScope  Scope = 0
	RefreshScope Scope = 1
)

type Role string

const (
	// RoleAdmin manages people and agent accounts and sees logs and monitoring. It
	// opens no app.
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
	// binds agents and programs only, since a person's access is always both.
	WriteAccess []string `json:"write_access"`
	// PrincipalID is the person a standing agent acts for; per-user app data
	// resolves to them. Empty for everyone else.
	PrincipalID string `json:"principal_id"`
	HasMFA      bool   `json:"has_mfa"`
	DisplayName string `json:"display_name"`
	// Program is true when a program acts for this person, with only what they
	// allowed it.
	Program bool `json:"-"`
}

// adminSuffix makes the grant that manages an app out of the app's name.
const adminSuffix = "_admin"

// ManagedApps are the apps with a separate grant for managing them.
func ManagedApps() []string {
	return []string{"books", "factory"}
}

// AdminGrant is the grant that manages app, such as "books_admin".
func AdminGrant(app string) string {
	return app + adminSuffix
}

// CanOpen reports whether u may use app. No role opens an app by itself.
func (u User) CanOpen(app string) bool {
	return slices.Contains(u.AppAccess, app)
}

// CanWrite reports whether u may change things in app.
func (u User) CanWrite(app string) bool {
	if u.Role == RoleAgent || u.Program {
		return slices.Contains(u.WriteAccess, app)
	}
	return slices.Contains(u.AppAccess, app)
}

// CanManage reports whether u may manage app. Only a person can.
func (u User) CanManage(app string) bool {
	return (u.Role == RoleUser || u.Role == RoleAdmin) &&
		slices.Contains(u.AppAccess, AdminGrant(app))
}
