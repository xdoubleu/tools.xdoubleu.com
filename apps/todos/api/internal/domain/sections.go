package domain

// Section is a board column of a project.
type Section struct {
	ID        string
	ProjectID string
	Name      string
	Position  int
}
