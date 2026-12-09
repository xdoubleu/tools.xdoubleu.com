//nolint:exhaustruct // fixtures set only the fields a case needs
package services

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

type waitingTasks struct {
	TaskStore
	cleared  int
	clearErr error
}

func (s *waitingTasks) Move(
	_ context.Context, _ uuid.UUID, status models.Status,
) (*models.Task, error) {
	return &models.Task{Status: status, Wait: &models.TaskWait{}}, nil
}

func (s *waitingTasks) ClearWait(context.Context, uuid.UUID) error {
	s.cleared++
	return s.clearErr
}

func TestMoveStageEndsTheWaitOfATaskLeavingWaiting(t *testing.T) {
	ctx := context.Background()
	store := &waitingTasks{}

	task, err := moveStage(ctx, store, uuid.New(), models.StatusReady)
	require.NoError(t, err)
	assert.Nil(t, task.Wait)
	assert.Equal(t, 1, store.cleared)

	task, err = moveStage(ctx, store, uuid.New(), models.StatusWaiting)
	require.NoError(t, err)
	assert.NotNil(t, task.Wait)
	assert.Equal(t, 1, store.cleared, "a move into Waiting keeps the wait")

	store.clearErr = errors.New("boom")
	_, err = moveStage(ctx, store, uuid.New(), models.StatusDone)
	require.Error(t, err)
}
