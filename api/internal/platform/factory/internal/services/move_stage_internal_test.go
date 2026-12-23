//nolint:exhaustruct // fixtures set only the fields a case needs
package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

type waitingTasks struct {
	TaskStore
	cleared  int
	clearErr error
}

func (s *waitingTasks) Move(
	_ context.Context, _ uuid.UUID, status domain.Status,
) (*domain.Task, error) {
	return &domain.Task{Status: status, Wait: &domain.TaskWait{}}, nil
}

func (s *waitingTasks) ClearWait(context.Context, uuid.UUID) error {
	s.cleared++
	return s.clearErr
}

func TestMoveStageEndsTheWaitOfATaskWaitingOnMove(t *testing.T) {
	ctx := context.Background()
	store := &waitingTasks{}

	task, err := moveStage(ctx, store, uuid.New(), domain.StatusReady)
	require.NoError(t, err)
	assert.Nil(t, task.Wait)
	assert.Equal(t, 1, store.cleared)

	task, err = moveStage(ctx, store, uuid.New(), domain.StatusInReview)
	require.NoError(t, err)
	assert.Nil(t, task.Wait, "a move to any column ends the wait")
	assert.Equal(t, 2, store.cleared)

	store.clearErr = errors.New("boom")
	_, err = moveStage(ctx, store, uuid.New(), domain.StatusDone)
	require.Error(t, err)
}
