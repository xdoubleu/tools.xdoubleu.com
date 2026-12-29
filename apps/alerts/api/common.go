package alerts

import (
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

func created(op *huma.Operation)   { op.DefaultStatus = 201 }
func noContent(op *huma.Operation) { op.DefaultStatus = 204 }

// idOf reads an ID from an address. One that is none finds nothing, like any
// other unknown ID.
func idOf(raw string) uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil
	}
	return id
}
