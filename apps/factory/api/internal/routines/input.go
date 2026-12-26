package routines

import (
	"github.com/google/uuid"
)

// Input is the editable part of a routine.
type Input struct {
	Name            string
	RepoID          uuid.UUID
	Enabled         bool
	IntervalMinutes int
}
