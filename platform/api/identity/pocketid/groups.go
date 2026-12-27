package pocketid

import (
	"context"
	"slices"

	"tools.xdoubleu.com/platform/api/domain"
)

// AdminGroup is the Pocket ID group whose members manage people and agents and
// see monitoring. Every app has a group with the app's own name, and some have
// one for managing it.
const AdminGroup = "tools_admin"

// Access is what a person may do: which apps, and whether they are admin.
type Access interface {
	// SetPersonAccess replaces userID's access. It leaves apps outside known
	// alone, and never touches an agent or service account.
	SetPersonAccess(
		ctx context.Context, userID string, admin bool, granted, known []string,
	) error
}

// GroupAccess turns Pocket ID's groups into access.
type GroupAccess struct {
	access Access
	apps   func() []string
	// changed makes a changed access count at once.
	changed func()
}

// NewGroupAccess calls apps every time, because the apps start later.
func NewGroupAccess(
	access Access, apps func() []string, changed func(),
) *GroupAccess {
	return &GroupAccess{access: access, apps: apps, changed: changed}
}

// Apply makes userID's access what Pocket ID's groups say. Other groups, such as
// another service's, are ignored.
func (g *GroupAccess) Apply(ctx context.Context, userID string, groups []string) error {
	apps := slices.Clone(g.apps())
	for _, app := range domain.ManagedApps() {
		apps = append(apps, domain.AdminGrant(app))
	}
	granted := []string{}
	for _, app := range apps {
		if slices.Contains(groups, app) {
			granted = append(granted, app)
		}
	}
	err := g.access.SetPersonAccess(
		ctx, userID, slices.Contains(groups, AdminGroup), granted, apps,
	)
	if err != nil {
		return err
	}
	g.changed()
	return nil
}
