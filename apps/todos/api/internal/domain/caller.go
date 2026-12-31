package domain

// Caller is who a Todos operation acts as: the signed-in person, the groups
// they hold, and whether they are an instance admin.
type Caller struct {
	UserID string
	Groups []string
	Admin  bool
}
