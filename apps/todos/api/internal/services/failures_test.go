package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	tododb "tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

var errInjected = errors.New("injected database failure")

type todosOp func(
	context.Context, *services.TodosService, string, domain.Task,
) error

func noID() uuid.NullUUID { return uuid.NullUUID{UUID: uuid.Nil, Valid: false} }

func input(title string) domain.TaskInput {
	//nolint:exhaustruct //the other fields are optional
	return domain.TaskInput{Title: title}
}

// Every database call of every operation fails once, and the operation says so.
func TestDatabaseFailuresAreReturned(t *testing.T) {
	ctx := context.Background()
	sound := services.NewTodosService(tododb.New(testDB), time.Now)

	ops := map[string]todosOp{
		"create": func(
			ctx context.Context, s *services.TodosService, owner string, _ domain.Task,
		) error {
			_, err := s.CreateTask(ctx, owner, noID(), input("new"))
			return err
		},
		"update": func(
			ctx context.Context, s *services.TodosService, owner string,
			task domain.Task,
		) error {
			_, err := s.UpdateTask(ctx, owner, uuid.MustParse(task.ID), input("renamed"))
			return err
		},
		"complete recurring": func(
			ctx context.Context, s *services.TodosService, owner string,
			task domain.Task,
		) error {
			_, err := s.SetTaskDone(ctx, owner, uuid.MustParse(task.ID), true)
			return err
		},
		"quick add": func(
			ctx context.Context, s *services.TodosService, owner string, _ domain.Task,
		) error {
			_, err := s.QuickAdd(ctx, owner, noID(), "Call #p @l", time.Time{})
			return err
		},
	}

	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			for calls := 0; ; calls++ {
				in := input("recurring")
				in.RecurRule = "every 3 days"
				// Its own user, so the rows read don't grow from pass to pass.
				owner := uuid.NewString()
				task, err := sound.CreateTask(ctx, owner, noID(), in)
				require.NoError(t, err)

				f := &testhelper.Fuse{Left: calls, Err: errInjected, Blown: false}
				db := testhelper.FailingDB{DB: testDB, Fuse: f}
				err = op(ctx, services.NewTodosService(tododb.New(db), time.Now), owner, task)
				if !f.Blown {
					require.NoError(t, err)
					return
				}
				assert.Error(t, err, "database call %d", calls+1)
			}
		})
	}
}

func TestInvalidInputIsRejected(t *testing.T) {
	ctx := context.Background()
	s := services.NewTodosService(tododb.New(testDB), time.Now)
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
