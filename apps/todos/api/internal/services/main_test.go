package services_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/todos/api/internal/domain"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
)

// userID is the Todos account the fake repository scopes rows to.
const userID = "11111111-1111-4111-8111-111111111111"

type testService struct {
	svc  *services.TodosService
	repo *fakeRepo
	now  time.Time
}

func newTestService(t *testing.T) *testService {
	t.Helper()
	f := &testService{
		svc: nil, repo: newFakeRepo(),
		now: time.Date(2026, 5, 8, 10, 0, 0, 0, time.UTC),
	}
	f.svc = services.NewTodosService(f.repo, func() time.Time { return f.now })
	return f
}

func noID() uuid.NullUUID { return uuid.NullUUID{UUID: uuid.Nil, Valid: false} }

func input(title string) domain.TaskInput {
	//nolint:exhaustruct // the other fields are optional
	return domain.TaskInput{Title: title}
}
