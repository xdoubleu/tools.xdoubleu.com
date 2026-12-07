package services

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

type depStore struct {
	TaskStore
	have []int64
}

func (d depStore) ByKeys(_ context.Context, _ []uuid.UUID, nums []int64) ([]models.Task, error) {
	var out []models.Task
	for _, n := range nums {
		for _, h := range d.have {
			if n == h {
				out = append(out, models.Task{Number: n})
			}
		}
	}
	return out, nil
}

func TestCheckDependencies(t *testing.T) {
	s := &TaskService{repo: depStore{have: []int64{5}}}
	ctx := t.Context()

	for _, ok := range []string{
		"no deps",
		"Part of X (T-1).\nDepends on: T-5\n\nbody",
		"the slice that depends on slice 1/5 is later",
	} {
		require.NoError(t, s.checkDependencies(ctx, ok), ok)
	}

	for body, want := range map[string]string{
		"Depends on slice 1/5":                   "slice 1/5",
		"Part of X (T-1).\nDepends on: T-9, T-5": "T-9",
		"Done. Depends on: T-9 and T-9":          "T-9",
	} {
		err := s.checkDependencies(ctx, body)
		require.Error(t, err, body)
		assert.Equal(t, http.StatusBadRequest, status(t, err))
		assert.Contains(t, err.Error(), want)
	}
}
