package domain

// Tag is the shape shared by projects and labels.
type Tag struct {
	ID    string
	Name  string
	Color string
}

type (
	Project = Tag
	Label   = Tag
)
