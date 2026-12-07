//nolint:exhaustruct // fixtures set only the fields a case needs
package local_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/local"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/sqlite"
)

type routineEnv struct {
	svc    *services.Services
	url    string
	repoID string
}

func newRoutineEnv(t *testing.T) *routineEnv {
	t.Helper()
	store, err := sqlite.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	svc := local.NewServices(store, nil)
	repo, err := svc.Repos.Create(t.Context(), models.Actor{
		Kind: models.ActorHuman, ID: "local", Browser: true, Admin: true,
	}, services.RepoInput{
		Owner: "acme", Name: "widgets", DefaultBranch: "main", TimeLimitMinutes: 30,
	})
	require.NoError(t, err)
	ts := httptest.NewServer(local.Handler(svc, nil,
		fstest.MapFS{"index.html": {Data: []byte("x")}}, slog.New(slog.DiscardHandler)))
	t.Cleanup(ts.Close)
	return &routineEnv{svc: svc, url: ts.URL, repoID: repo.ID.String()}
}

func (e *routineEnv) do(
	t *testing.T, browser bool, method, path, body string,
) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, e.url+path,
		strings.NewReader(body))
	require.NoError(t, err)
	if browser {
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, string(out)
}

func TestRoutinesAPIIsForTheBoardPage(t *testing.T) {
	e := newRoutineEnv(t)
	body := `{"repoId":"` + e.repoID + `","enabled":true,"intervalMinutes":60}`

	code, _ := e.do(t, false, http.MethodPut, "/local/routines/sweep", body)
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = e.do(t, false, http.MethodGet, "/local/routines", "")
	assert.Equal(t, http.StatusForbidden, code)

	code, _ = e.do(t, true, http.MethodPut, "/local/routines/sweep", body)
	assert.Equal(t, http.StatusOK, code)
	code, out := e.do(t, true, http.MethodGet, "/local/routines", "")
	assert.Equal(t, http.StatusOK, code)
	assert.Contains(t, out, `"name":"sweep"`)
	assert.Contains(t, out, `"repo":"acme/widgets"`)

	code, _ = e.do(t, true, http.MethodPut, "/local/routines/sweep", "nope")
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = e.do(t, true, http.MethodPut, "/local/routines/Bad_Name", body)
	assert.Equal(t, http.StatusBadRequest, code)
	code, _ = e.do(t, true, http.MethodPost, "/local/routines/ghost/run", "")
	assert.Equal(t, http.StatusNotFound, code)

	code, _ = e.do(t, false, http.MethodPost, "/local/routines/sweep/run", "")
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = e.do(t, true, http.MethodPost, "/local/routines/sweep/run", "")
	assert.Equal(t, http.StatusOK, code)
	code, _ = e.do(t, true, http.MethodPost, "/local/routines/sweep/run", "")
	assert.Equal(t, http.StatusConflict, code)
	code, _ = e.do(t, true, http.MethodPost, "/local/routines/sweep/stop", "")
	assert.Equal(t, http.StatusOK, code)

	code, _ = e.do(t, false, http.MethodDelete, "/local/routines/sweep", "")
	assert.Equal(t, http.StatusForbidden, code)
	code, _ = e.do(t, true, http.MethodDelete, "/local/routines/sweep", "")
	assert.Equal(t, http.StatusOK, code)
}

func TestSchedulerRunsEnabledRoutinesOnce(t *testing.T) {
	e := newRoutineEnv(t)
	body := `{"repoId":"` + e.repoID + `","enabled":true,"intervalMinutes":60}`
	off := `{"repoId":"` + e.repoID + `","enabled":false,"intervalMinutes":60}`
	e.do(t, true, http.MethodPut, "/local/routines/on", body)
	e.do(t, true, http.MethodPut, "/local/routines/off", off)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		local.Scheduler{
			Jobs: e.svc.Jobs, Logger: slog.New(slog.DiscardHandler),
			Every: 5 * time.Millisecond,
		}.Run(ctx)
	}()
	time.Sleep(60 * time.Millisecond) // several ticks
	cancel()
	<-done

	routines, err := e.svc.Jobs.ListRoutines(t.Context())
	require.NoError(t, err)
	byName := map[string]models.Routine{}
	for _, r := range routines {
		byName[r.Name] = r
	}
	require.NotNil(t, byName["on"].LastJob)
	assert.Equal(t, models.JobQueued, byName["on"].LastJob.Status)
	assert.Nil(t, byName["off"].LastJob)
}
