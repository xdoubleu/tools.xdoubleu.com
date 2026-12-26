package routines

import (
	"context"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

type savedRoutines struct {
	Store
	saved int
}

func (s *savedRoutines) Save(
	_ context.Context,
	r domain.Routine,
) (*domain.Routine, error) {
	s.saved++
	return &r, nil
}
