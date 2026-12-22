package services

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/internal/models"
)

func scheduledItem(description, due string) models.Item {
	it := nextItem(description)
	it.Due = due
	return it
}

// projectFixture is one path of items; projectID, when set, is the user's
// shared project.
func projectFixture(projectID *string, items ...models.Item) *fakeLearningPathsStore {
	//nolint:exhaustruct //fixture path
	lp := &models.LearningPath{ID: uuid.New(), UserID: "user-1", Title: "Architecture"}
	//nolint:exhaustruct //fixture store
	store := &fakeLearningPathsStore{
		lp:      lp,
		modules: []models.Module{{ID: uuid.New(), Items: items}},
	}
	if projectID != nil {
		store.userProjectID = *projectID
	}
	return store
}

func TestDeletePath_WithoutProjectOnlyRemovesTasks(t *testing.T) {
	task := "t-1"
	item := nextItem("read")
	item.TodoistTaskID = &task
	store := projectFixture(nil, item)
	svc, mock := newTestTodoistService(store)

	require.NoError(t, svc.DeletePath(t.Context(), "user-1", store.lp, store.modules))

	assert.Equal(t, "t-1", mock.LastDeletedID)
}

func TestDeletePath_NotConnectedIsNoOp(t *testing.T) {
	projectID := "proj-1"
	store := projectFixture(&projectID, nextItem("read"))
	svc, mock := newTestTodoistService(store)
	//nolint:exhaustruct //fixture connections
	svc.oauthRepo = &fakeConnections{connected: false}

	require.NoError(t, svc.DeletePath(t.Context(), "user-1", store.lp, store.modules))
	assert.Empty(t, mock.LastDeletedID)
}
