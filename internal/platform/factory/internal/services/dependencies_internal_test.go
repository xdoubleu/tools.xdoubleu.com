package services

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

type depStore struct {
	TaskStore
	have []int64
	body string
}

func (d depStore) Get(context.Context, uuid.UUID) (*domain.Task, error) {
	var task domain.Task
	task.Body = d.body
	return &task, nil
}

func (d depStore) ByKeys(
	_ context.Context,
	_ []uuid.UUID,
	nums []int64,
) ([]domain.Task, error) {
	var out []domain.Task
	for _, n := range nums {
		if slices.Contains(d.have, n) {
			var task domain.Task
			task.Number = n
			out = append(out, task)
		}
	}
	return out, nil
}

func TestCheckDependencies(t *testing.T) {
	s := &TaskService{
		repo:  depStore{TaskStore: nil, have: []int64{5}, body: ""},
		repos: nil,
	}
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

func TestMoveToReadyChecksDependencies(t *testing.T) {
	s := &TaskService{repo: depStore{
		TaskStore: nil, have: nil, body: "Depends on slice 1/5",
	}, repos: nil}
	admin := domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: true, Via: "",
	}
	_, err := s.Move(t.Context(), admin, uuid.New(), domain.StatusReady)
	assert.Equal(t, http.StatusBadRequest, status(t, err))
}
