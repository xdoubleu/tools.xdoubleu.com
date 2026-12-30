// Package factoryboard names the system-owned Todos board the factory uses.
package factoryboard

const (
	// Owner is the Todos owner of the shared board, not a person's account.
	Owner = "system:factory"
	// AdminGroup is the group whose members may use the shared board.
	AdminGroup = "factory_admin"
	// ProjectID is the Factory project seeded by a Todos migration.
	ProjectID = "f0000000-0000-4000-8000-000000000001"
	// HookID is the seeded Alerts webhook and the matching Alerts app hook.
	HookID = "f0000000-0000-4000-8000-000000000201"
	// HookName is the Todos webhook name, used as the author of its comments.
	HookName = "Alerts"
)
