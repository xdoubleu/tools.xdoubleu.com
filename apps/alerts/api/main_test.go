package alerts_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	alerts "tools.xdoubleu.com/apps/alerts/api"
	"tools.xdoubleu.com/apps/alerts/api/internal/alertstest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/service"
)

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	testDB = alertstest.DB()
	// service.Run creates the job-runs table before it calls Start.
	if err := jobqueue.CreateTable(context.Background(), testDB); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

type world struct {
	t        *testing.T
	app      *alerts.Alerts
	internet *alertstest.Internet
}

func newWorld(t *testing.T) world {
	t.Helper()
	_, err := testDB.Exec(context.Background(),
		"TRUNCATE alerts.rules, alerts.todos_hooks, alerts.deliveries, alerts.settings")
	require.NoError(t, err)
	//nolint:exhaustruct // nothing asked yet
	internet := &alertstest.Internet{
		Answers: map[string]func(alertstest.Request) (int, string){},
	}
	return world{
		t: t, app: alertstest.New(testDB, alertstest.Env(), internet),
		internet: internet,
	}
}

func (w world) router() http.Handler {
	mux := http.NewServeMux()
	r := gate.New(mux, logging.NewNopLogger(), service.Visitor{}, access.Groups{
		Users: "alerts", Admins: "", Needs: nil, Connections: nil,
		Sends: nil, Through: nil,
	})
	w.app.Routes("alerts", r)
	return mux
}

func (w world) serve(req *http.Request) (int, string) {
	rec := httptest.NewRecorder()
	w.router().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (w world) send(method, path, body string) (int, string) {
	return w.sendAs(alertstest.UserID, "alerts", method, path, body)
}

func (w world) sendAs(userID, groups, method, path, body string) (int, string) {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("X-User-Id", userID)
	r.Header.Set("X-User-Groups", groups)
	return w.serve(r)
}

func (w world) ingest(path, body string) (int, string) {
	return w.send(http.MethodPost, path, body)
}

func decode[T any](t *testing.T, body string) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal([]byte(body), &out), body)
	return out
}

func (w world) createHook(name, rawURL string) alerts.TodoHook {
	w.t.Helper()
	body, err := json.Marshal(map[string]string{
		"name": name, "url": rawURL,
	})
	require.NoError(w.t, err)
	status, resp := w.send(http.MethodPost, "/todos-hooks", string(body))
	require.Equal(w.t, http.StatusCreated, status, resp)
	return decode[alerts.TodoHook](w.t, resp)
}

func (w world) createRule(fields map[string]any) alerts.Rule {
	w.t.Helper()
	body, err := json.Marshal(fields)
	require.NoError(w.t, err)
	status, resp := w.send(http.MethodPost, "/rules", string(body))
	require.Equal(w.t, http.StatusCreated, status, resp)
	return decode[alerts.Rule](w.t, resp)
}

func (w world) setSlack(rawURL string) {
	w.t.Helper()
	body, err := json.Marshal(map[string]string{"slackWebhookUrl": rawURL})
	require.NoError(w.t, err)
	status, resp := w.send(http.MethodPut, "/settings", string(body))
	require.Equal(w.t, http.StatusOK, status, resp)
}

func httptestRequest(
	method, path, body string, headers map[string]string,
) *http.Request {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	return r
}

func parseTime(raw string) (string, error) {
	_, err := time.Parse(time.RFC3339, raw)
	return raw, err
}

type processedCounts struct {
	Processed int `json:"processed"`
	Failed    int `json:"failed"`
}
