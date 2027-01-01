package domain

// Tag is the shape shared by projects and labels.
type Tag struct {
	ID    string
	Name  string
	Color string
	// Locked projects, created for the owner by the service or another app,
	// cannot be removed.
	Locked bool
}

type (
	Project = Tag
	Label   = Tag
)
