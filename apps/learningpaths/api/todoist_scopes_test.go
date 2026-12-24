package learningpaths_test

import (
	"net/url"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/learningpathstest"
	lpdb "tools.xdoubleu.com/apps/learningpaths/api/internal/outbound/postgres"
	learningpathsv1 "tools.xdoubleu.com/gen/learningpaths/v1"
	"tools.xdoubleu.com/internal/kit/crypto"
)

func TestConnectTodoist_RequestsCommaSeparatedScopes(t *testing.T) {
	client := learningpathstest.NewTodoistClient(getRoutes())

	resp, err := client.ConnectTodoist(
		newCtx(), &learningpathsv1.ConnectTodoistRequest{},
	)
	require.NoError(t, err)
	parsed, err := url.Parse(resp.AuthorizeUrl)
	require.NoError(t, err)
	assert.Equal(t,
		"data:read_write,data:delete,project:delete", parsed.Query().Get("scope"),
	)
}

// TestGetTodoistConnectionStatus_TaskAddOnlyNeedsReconnect covers the
// backfilled rows authorized before the pipeline needed projects and deletes.
func TestGetTodoistConnectionStatus_TaskAddOnlyNeedsReconnect(t *testing.T) {
	learningpathstest.SeedTodoistConnection(t, testDB, "task:add")
	client := learningpathstest.NewTodoistClient(getRoutes())

	resp, err := client.GetTodoistConnectionStatus(
		newCtx(),
		&learningpathsv1.GetTodoistConnectionStatusRequest{},
	)
	require.NoError(t, err)
	assert.True(t, resp.Connected)
	assert.True(t, resp.NeedsReconnect)
}

func TestGetTodoistSyncState_ReportsProjectAndTasks(t *testing.T) {
	learningpathstest.SeedTodoistConnection(
		t,
		testDB,
		"data:read_write,data:delete,project:delete",
	)
	testSealer, err := crypto.New(testCfg.EncryptionKey)
	require.NoError(t, err)
	repo := lpdb.New(testDB, testSealer).LearningPaths
	pathID, itemID := learningpathstest.SeedPath(t, testDB, userID)
	require.NoError(t, repo.SetUserTodoistProjectID(t.Context(), userID, "proj-1"))
	require.NoError(t, repo.SetItemTodoistTaskID(t.Context(), itemID, "task-1"))

	client := learningpathstest.NewTodoistClient(getRoutes())
	resp, err := client.GetTodoistSyncState(
		newCtx(),
		&learningpathsv1.GetTodoistSyncStateRequest{LearningPathId: pathID.String()},
	)
	require.NoError(t, err)

	assert.True(t, resp.Connected)
	assert.False(t, resp.NeedsReconnect)
	assert.Equal(t, "proj-1", resp.TodoistProjectId)
	assert.Equal(t, "M1", resp.ActiveModule)
	require.Len(t, resp.Items, 1)
	assert.Equal(t, itemID.String(), resp.Items[0].ItemId)
	assert.Equal(t, "task-1", resp.Items[0].TodoistTaskId)
}

func TestGetTodoistSyncState_Errors(t *testing.T) {
	client := learningpathstest.NewTodoistClient(getRoutes())

	_, err := client.GetTodoistSyncState(
		newCtx(),
		&learningpathsv1.GetTodoistSyncStateRequest{LearningPathId: "not-a-uuid"},
	)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	foreignPath, _ := learningpathstest.SeedPath(t, testDB, "someone-else")
	_, err = client.GetTodoistSyncState(
		newCtx(),
		&learningpathsv1.GetTodoistSyncStateRequest{
			LearningPathId: foreignPath.String(),
		},
	)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	_, err = client.GetTodoistSyncState(
		newCtx(),
		&learningpathsv1.GetTodoistSyncStateRequest{LearningPathId: uuid.NewString()},
	)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}
