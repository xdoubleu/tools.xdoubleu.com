package http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/common/api/gate/gatetest"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//nolint:gochecknoglobals //needed for tests
var testApp *todos.Todos

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

const testBoardHookKey = "0123456789abcdef0123456789abcdef" +
	"0123456789abcdef0123456789abcdef"

func TestMain(m *testing.M) {
	pocketID := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/oidc/token" {
				http.NotFound(w, r)
				return
			}
			if err := r.ParseForm(); err != nil ||
				r.Form.Get("client_id") != "todos-hooks" ||
				r.Form.Get("redirect_uri") != "https://todos.xdoubleu.com/hooks/callback" ||
				r.Form.Get("code_verifier") == "" {
				http.Error(w, "bad token request", http.StatusBadRequest)
				return
			}
			code := r.Form.Get("code")
			if code == "" || code == "bad" {
				http.Error(w, "bad code", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]any{
				"access_token": "key-" + code,
				"token_type":   "Bearer",
				"expires_in":   31536000,
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		}))
	testApp, testDB = todostest.New(
		todos.WithPocketID("https://id.example", pocketID.URL, "https://todos.xdoubleu.com"),
		todos.WithBoardHookKey(testBoardHookKey),
	)
	code := m.Run()
	pocketID.Close()
	os.Exit(code)
}

func getRoutes() http.Handler {
	return gatetest.BuildMux(todos.Standalone{Todos: testApp})
}
