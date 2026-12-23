package todos_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/todos/internal/domain"
	"tools.xdoubleu.com/apps/todos/internal/repositories"
	"tools.xdoubleu.com/apps/todos/internal/services"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

var errInjected = errors.New("injected database failure")

type todosOp func(context.Context, *services.TodosService, domain.Task) error

func noID() uuid.NullUUID { return uuid.NullUUID{UUID: uuid.Nil, Valid: false} }

func input(title string) domain.TaskInput {
	//nolint:exhaustruct //the other fields are optional
	return domain.TaskInput{Title: title}
}

// Every database call of every operation fails once, and the operation says so.
func TestDatabaseFailuresAreReturned(t *testing.T) {
	ctx := context.Background()
	sound := services.NewTodosService(repositories.New(testDB), time.Now)

	ops := map[string]todosOp{
		"create": func(ctx context.Context, s *services.TodosService, _ domain.Task) error {
			_, err := s.CreateTask(ctx, userID, noID(), input("new"))
			return err
		},
		"update": func(
			ctx context.Context, s *services.TodosService, task domain.Task,
		) error {
			_, err := s.UpdateTask(ctx, userID, uuid.MustParse(task.ID), input("renamed"))
			return err
		},
		"complete recurring": func(
			ctx context.Context, s *services.TodosService, task domain.Task,
		) error {
			_, err := s.SetTaskDone(ctx, userID, uuid.MustParse(task.ID), true)
			return err
		},
		"quick add": func(
			ctx context.Context, s *services.TodosService, _ domain.Task,
		) error {
			name := uuid.NewString()
			_, err := s.QuickAdd(
				ctx, userID, noID(), "Call #p"+name+" @l"+name, time.Time{},
			)
			return err
		},
	}

	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			for calls := 0; ; calls++ {
				in := input("recurring")
				in.RecurRule = "every 3 days"
				task, err := sound.CreateTask(ctx, userID, noID(), in)
				require.NoError(t, err)

				f := &testhelper.Fuse{Left: calls, Err: errInjected, Blown: false}
				db := testhelper.FailingDB{DB: testDB, Fuse: f}
				err = op(ctx, services.NewTodosService(repositories.New(db), time.Now), task)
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
	s := services.NewTodosService(repositories.New(testDB), time.Now)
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
