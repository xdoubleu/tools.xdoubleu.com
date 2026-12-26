package jobaccounts

import (
	"github.com/google/uuid"
)

// Scope is the one job and task an agent account was made for.
type Scope struct {
	JobID  uuid.UUID
	TaskID uuid.UUID
}
