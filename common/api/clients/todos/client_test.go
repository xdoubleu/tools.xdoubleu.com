//nolint:exhaustruct // sparse fixtures
package todos_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/common/api/clients/todos"
)

func answering(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return server.URL
}

func TestClientAsksWithItsKey(t *testing.T) {
	const me = "11111111-1111-4111-8111-111111111111"
	address := answering(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer the key", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/todos/people/"+me+"/projects":
			_, _ = w.Write([]byte(`[{"id":"p1","name":"Learning paths"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/todos/people/"+me+"/projects":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"p2","name":"New"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/todos/people/"+me+"/tasks":
			assert.Equal(t, "p1", r.URL.Query().Get("projectId"))
			assert.Equal(t, "open", r.URL.Query().Get("view"))
			_, _ = w.Write([]byte(`[{"id":"t1","title":"Read","done":false}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/todos/people/"+me+"/tasks":
			var body todos.NewTask
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "t1", body.ID)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"t1","title":"Read","done":false}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/todos/people/"+me+"/tasks/t1":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	client := todos.NewClient(address, "the key")
	require.True(t, client.Configured())

	projects, err := client.ListProjects(t.Context(), me)
	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, "Learning paths", projects[0].Name)

	created, err := client.CreateProject(t.Context(), me, "New")
	require.NoError(t, err)
	assert.Equal(t, "p2", created.ID)

	tasks, err := client.ListTasks(t.Context(), me, "p1", "open")
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	assert.Equal(t, "Read", tasks[0].Title)

	task, err := client.CreateTask(t.Context(), me, todos.NewTask{
		ID: "t1", Title: "Read", ProjectID: "p1",
	})
	require.NoError(t, err)
	assert.Equal(t, "t1", task.ID)

	require.NoError(t, client.DeleteTask(t.Context(), me, "t1"))
}

func TestClientFailsWithoutKeyOrUsableAnswer(t *testing.T) {
	_, err := todos.NewClient("http://127.0.0.1:1", "").ListProjects(t.Context(), "me")
	require.ErrorIs(t, err, todos.ErrNoKey)

	refused := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err = todos.NewClient(refused, "the key").ListProjects(t.Context(), "me")
	require.ErrorIs(t, err, todos.ErrRefused)

	missing := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	require.NoError(t, todos.NewClient(missing, "the key").
		DeleteTask(t.Context(), "me", "gone"))
}
