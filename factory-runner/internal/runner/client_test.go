package runner_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func serve(t *testing.T, h http.HandlerFunc) *runner.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return runner.NewClient(srv.URL+"/", "1.2.3")
}

func TestPairSendsTheCodeAndReturnsTheToken(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/Pair", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Empty(t, r.Header.Get("Authorization"))
		body := make([]byte, 200)
		n, _ := r.Body.Read(body)
		assert.JSONEq(t, `{"code":"ABCDE-FGHJK","version":"1.2.3"}`, string(body[:n]))
		_, _ = w.Write([]byte(`{"deviceToken":"frt_x","runnerName":"Home Mac"}`))
	})
	token, name, err := c.Pair(context.Background(), "ABCDE-FGHJK")
	require.NoError(t, err)
	assert.Equal(t, "frt_x", token)
	assert.Equal(t, "Home Mac", name)
}

func TestPairWithoutATokenIsAnError(t *testing.T) {
	c := serve(
		t,
		func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) },
	)
	_, _, err := c.Pair(context.Background(), "x")
	require.Error(t, err)
}

func TestHeartbeatSendsTheBearerToken(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/Heartbeat", r.URL.Path)
		assert.Equal(t, "Bearer frt_x", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{}`))
	})
	require.NoError(t, c.Heartbeat(context.Background(), "frt_x"))
}

func TestServerErrorsKeepTheirCode(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"unauthenticated","message":"unknown device token"}`))
	})
	err := c.Heartbeat(context.Background(), "frt_x")
	require.Error(t, err)
	assert.True(t, runner.Unauthenticated(err))
	assert.Contains(t, err.Error(), "unknown device token")

	_, _, err = c.Pair(context.Background(), "x")
	assert.True(t, runner.Unauthenticated(err))
}

func TestOtherFailures(t *testing.T) {
	plain := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>"))
	})
	err := plain.Heartbeat(context.Background(), "t")
	require.Error(t, err)
	assert.False(t, runner.Unauthenticated(err))
	assert.Contains(t, err.Error(), "502")

	garbage := serve(
		t,
		func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("nope")) },
	)
	require.Error(t, garbage.Heartbeat(context.Background(), "t"))

	down := runner.NewClient("http://127.0.0.1:1", "v")
	require.Error(t, down.Heartbeat(context.Background(), "t"))

	bad := runner.NewClient("http://bad host", "v")
	require.Error(t, bad.Heartbeat(context.Background(), "t"))
}

func TestUnauthenticatedIgnoresOtherErrors(t *testing.T) {
	assert.False(t, runner.Unauthenticated(nil))
	assert.False(t, runner.Unauthenticated(context.Canceled))
}

func TestHeartbeatKeepsTheQueuedCountTheServerReports(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"queuedJobs": 3}`))
	})
	require.NoError(t, c.Heartbeat(context.Background(), "frt_x"))
	assert.Equal(t, 3, c.Queued())
}

func TestHeartbeatReportsTheLocalAllowlist(t *testing.T) {
	var got string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 300)
		n, _ := r.Body.Read(body)
		got = string(body[:n])
		_, _ = w.Write([]byte(`{}`))
	})
	c.Repos = func() []string { return []string{"a/b"} }
	require.NoError(t, c.Heartbeat(context.Background(), "frt_x"))
	assert.JSONEq(t, `{"version":"1.2.3","repos":["a/b"],"reposReported":true}`, got)

	c.Repos = func() []string { return nil }
	require.NoError(t, c.Heartbeat(context.Background(), "frt_x"))
	assert.JSONEq(t, `{"version":"1.2.3","reposReported":true}`, got)
}

func TestHeartbeatReportsWhyJobsAreOff(t *testing.T) {
	var got string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 300)
		n, _ := r.Body.Read(body)
		got = string(body[:n])
		_, _ = w.Write([]byte(`{}`))
	})
	c.JobsOff = func() string { return "container 0.1 unsupported" }
	require.NoError(t, c.Heartbeat(context.Background(), "frt_x"))
	assert.JSONEq(t, `{"version":"1.2.3","jobsOff":"container 0.1 unsupported"}`, got)
}

func TestHeartbeatKeepsTheLingeringCountTheServerReports(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"lingeringPullRequests": 2}`))
	})
	require.NoError(t, c.Heartbeat(context.Background(), "frt_x"))
	assert.Equal(t, 2, c.Lingering())
}

func TestTheServerIsToldAboutALimitInTheRequestBody(t *testing.T) {
	var body map[string]any
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = nil
		require.NoError(t, json.Unmarshal(raw, &body))
		_, _ = w.Write([]byte(`{}`))
	})
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))

	require.NoError(t, c.CompleteJob(context.Background(), "frt_x", "j1", runner.JobEnd{
		Succeeded: false, Outcome: "stopped", SessionID: "", PRURL: "",
		Limited: true, ResetsAt: at, Blocked: "", WaitingOn: nil,
		FinishedHarness: "", FinishedModel: "", Times: nil, Total: 0,
	}))
	assert.Equal(t, true, body["limited"])
	assert.Equal(t, "2030-01-02T02:04:05Z", body["limitResetsAt"], "UTC, RFC3339")

	require.NoError(t, c.CompleteJob(context.Background(), "frt_x", "j1", runner.JobEnd{
		Succeeded: true, Outcome: "done", SessionID: "", PRURL: "",
		Limited: false, ResetsAt: time.Time{}, Blocked: "", WaitingOn: nil,
		FinishedHarness: "", FinishedModel: "", Times: nil, Total: 0,
	}))
	assert.NotContains(t, body, "limited", "absent when not limited")
	assert.NotContains(t, body, "limitResetsAt")
}

func TestAddJobCommentPostsTheNote(t *testing.T) {
	var body string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/AddJobComment", r.URL.Path)
		raw := make([]byte, 300)
		n, _ := r.Body.Read(raw)
		body = string(raw[:n])
		_, _ = w.Write([]byte(`{}`))
	})
	require.NoError(t, c.AddJobComment(context.Background(), "frt_x", "j1", "Attempt 2"))
	assert.JSONEq(t, `{"jobId":"j1","body":"Attempt 2"}`, body)
}
