package services_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

func TestInvalidInputIsRejected(t *testing.T) {
	ctx := context.Background()
	f := newTestService(t)
	s := f.svc
	id := uuid.New()

	_, err := s.UpdateTask(ctx, userID, id, input(""))
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.UpdateTask(ctx, userID, id, input("missing"))
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = s.CreateSubtask(ctx, userID, id, noID(), "")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.CreateProject(ctx, userID, noID(), "", "")
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.UpdateLabel(ctx, userID, id, "", "")
	require.ErrorIs(t, err, services.ErrInvalid)
}
