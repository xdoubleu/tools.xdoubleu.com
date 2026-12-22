package runner_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
	"tools.xdoubleu.com/factory-runner/internal/runner"
)

func TestClaimJobReadsAJobOrNone(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/ClaimJob", r.URL.Path)
		assert.Equal(t, "Bearer frt_x", r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t,
			`{"maxJobs":2,"harness":"HARNESS_OPENCODE","model":"vendor/model"}`, string(body))
		_, _ = w.Write(
			[]byte(`{"job":{"id":"j1","taskId":"t1","repoOwner":"o","repoName":"n",` +
				`"defaultBranch":"main","prompt":"p",` +
				`"branch":"agent/x","timeLimitMinutes":45,` +
				`"mcpClientId":"agent-1","mcpClientSecret":"s3cret-value",` +
				`"resumeSessionId":"sess-1",` +
				`"review":{"humanReview":true,"reviewer":"o"}}}`),
		)
	})
	job, err := c.ClaimJob(
		context.Background(), "frt_x", 2, runner.HarnessOpenCode, "vendor/model",
	)
	require.NoError(t, err)
	assert.Equal(t, &runner.ClaimedJob{
		Routine: "", ChatID: "", LocalBranch: false,
		Review: &jobloop.ReviewDecision{HumanReview: true, Reviewer: "o"},
		RepoID: "",
		ID:     "j1", TaskID: "t1", RepoOwner: "o", RepoName: "n", DefaultBranch: "main",
		Prompt: "p", Branch: "agent/x",
		TimeLimitMinutes: 45,
		MCPClientID:      "agent-1", MCPClientSecret: "s3cret-value",
		ResumeSessionID: "sess-1",
	}, job)

	none := serve(
		t,
		func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) },
	)
	job, err = none.ClaimJob(
		context.Background(), "frt_x", 2, runner.HarnessClaudeCode, "",
	)
	require.NoError(t, err)
	assert.Nil(t, job)

	revoked := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"unauthenticated","message":"x"}`))
	})
	_, err = revoked.ClaimJob(
		context.Background(), "frt_x", 2, runner.HarnessClaudeCode, "",
	)
	assert.True(t, runner.Unauthenticated(err))
}

func TestCheckInSendsTheSessionAndReadsStop(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/CheckIn", r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"jobId":"j1","sessionId":"s1"}`, string(body))
		_, _ = w.Write([]byte(`{"stop":true,"nudge":"fix it"}`))
	})
	stop, nudge, err := c.CheckIn(context.Background(), "frt_x", "j1", "s1")
	require.NoError(t, err)
	assert.True(t, stop)
	assert.Equal(t, "fix it", nudge)

	quiet := serve(
		t,
		func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) },
	)
	stop, nudge, err = quiet.CheckIn(context.Background(), "frt_x", "j1", "")
	require.NoError(t, err)
	assert.False(t, stop)
	assert.Empty(t, nudge)
}

func TestCompleteJobSendsTheResult(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/CompleteJob", r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(
			t,
			`{"jobId":"j1","succeeded":true,"outcome":"done","sessionId":"s1",`+
				`"prUrl":"https://x/pr"}`,
			string(body),
		)
		_, _ = w.Write([]byte(`{}`))
	})
	require.NoError(
		t,
		c.CompleteJob(context.Background(), "frt_x", "j1", runner.JobEnd{
			Succeeded: true, Outcome: "done", SessionID: "s1", PRURL: "https://x/pr",
			Limited: false, ResetsAt: time.Time{}, Blocked: "", WaitingOn: nil,
			FinishedHarness: "", FinishedModel: "", Times: nil, Total: 0,
		}),
	)

	late := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write(
			[]byte(`{"code":"already_exists","message":"the job is no longer running"}`),
		)
	})
	require.Error(
		t,
		late.CompleteJob(context.Background(), "frt_x", "j1", runner.JobEnd{
			Succeeded: true, Outcome: "", SessionID: "", PRURL: "",
			Limited: false, ResetsAt: time.Time{}, Blocked: "", WaitingOn: nil,
			FinishedHarness: "", FinishedModel: "", Times: nil, Total: 0,
		}),
	)
}

func TestCompleteJobNamesWhatFinishedAfterAFallback(t *testing.T) {
	var body string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = w.Write([]byte(`{}`))
	})
	require.NoError(t, c.CompleteJob(context.Background(), "frt_x", "j1",
		runner.JobEnd{
			Succeeded: true, Outcome: "", SessionID: "", PRURL: "", Limited: false,
			ResetsAt: time.Time{}, Blocked: "", WaitingOn: nil,
			FinishedHarness: runner.HarnessOpenCode, FinishedModel: "vendor/model",
			Times: nil, Total: 0,
		}))
	assert.Contains(t, body, `"finishedHarness":"HARNESS_OPENCODE"`)
	assert.Contains(t, body, `"finishedModel":"vendor/model"`)
}

func TestCompleteJobSendsThePhaseTimings(t *testing.T) {
	var body string
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		_, _ = w.Write([]byte(`{}`))
	})
	p := runner.NewPhaseTimings(2*time.Second, 3*time.Second, 4*time.Second,
		5*time.Second, map[string]int{"gate": 1, "ci": 2})
	require.NoError(t, c.CompleteJob(context.Background(), "frt_x", "j1",
		runner.JobEnd{
			Succeeded: false, Outcome: "", SessionID: "", PRURL: "", Limited: false,
			ResetsAt: time.Time{}, Blocked: "", WaitingOn: nil,
			FinishedHarness: "", FinishedModel: "", Times: p, Total: 20 * time.Second,
		}))
	assert.Contains(t, body, `"timings":{"agentSeconds":2,"gatesSeconds":0,`+
		`"publishSeconds":3,`+
		`"ciSeconds":4,"mergeSeconds":5,"totalSeconds":20,"gateRetries":1,`+
		`"ciRetries":2}`)
}

func TestClaudeCodeRunsPrintModeWithoutTheAgentSDKOrAPromptInArgv(t *testing.T) {
	cmd := runner.ClaudeCode{Provider: ""}.Command()
	assert.Equal(t, []string{"claude", "claude", "-p"}, cmd[3:6])
	assert.Contains(t, cmd, "-p")
	assert.Contains(t, cmd, "stream-json")
	assert.Contains(t, cmd, "bypassPermissions")
}

func TestClaudeCodeReadsTheSessionIDFromItsStream(t *testing.T) {
	h := runner.ClaudeCode{Provider: ""}
	assert.Equal(t, "abc", h.SessionID([]byte(`{"type":"system","session_id":"abc"}`)))
	assert.Empty(t, h.SessionID([]byte(`{"type":"assistant"}`)))
	assert.Empty(t, h.SessionID([]byte(`not json with "session_id" in it`)))
	assert.Empty(t, h.SessionID(nil))
}

func TestGitHubURL(t *testing.T) {
	assert.Equal(t, "https://github.com/o/n.git", runner.GitHubURL("o", "n"))
}

func TestAppendJobEventsSendsTheLinesWithTheDeviceToken(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/AppendJobEvents", r.URL.Path)
		assert.Equal(t, "Bearer frt_x", r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t,
			`{"jobId":"j1","lines":[{"seq":4,"line":"a"},{"seq":5,"line":"b"}]}`, string(body))
		_, _ = w.Write([]byte(`{}`))
	})
	lines := []runner.EventLine{{Seq: 4, Line: "a"}, {Seq: 5, Line: "b"}}
	err := c.AppendJobEvents(context.Background(), "frt_x", "j1", lines)
	require.NoError(t, err)
}

func TestGetPushTokenReadsTheTokenAndTellsWhenPushingIsNotSetUp(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/GetPushToken", r.URL.Path)
		assert.Equal(t, "Bearer frt_x", r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"jobId":"j1"}`, string(body))
		_, _ = w.Write([]byte(`{"token":"ghs_abc","expiresAt":"2026-11-04T10:00:00Z"}`))
	})
	token, err := c.GetPushToken(context.Background(), "frt_x", "j1")
	require.NoError(t, err)
	assert.Equal(t, "ghs_abc", token)

	notSetUp := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusPreconditionFailed)
		_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"not configured"}`))
	})
	_, err = notSetUp.GetPushToken(context.Background(), "frt_x", "j1")
	require.Error(t, err)
	assert.True(t, runner.PushUnavailable(err))

	down := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"code":"unavailable","message":"retry"}`))
	})
	_, err = down.GetPushToken(context.Background(), "frt_x", "j1")
	require.Error(t, err)
	assert.False(t, runner.PushUnavailable(err), "a retryable failure is not final")
	assert.False(t, runner.PushUnavailable(errors.New("plain")))
}

func TestListFinishedTasksSendsTheIdsAndReadsTheDoneOnes(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/factory.v1.RunnerService/ListFinishedTasks", r.URL.Path)
		assert.Equal(t, "Bearer frt_x", r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"taskIds":["t1","t2"]}`, string(body))
		_, _ = w.Write([]byte(`{"taskIds":["t2"]}`))
	})
	done, err := c.ListFinishedTasks(context.Background(), "frt_x", []string{"t1", "t2"})
	require.NoError(t, err)
	assert.Equal(t, []string{"t2"}, done)
}
