package factory_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factory "tools.xdoubleu.com/apps/factory/api"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const alertSecret = "alert-secret"

// fakeThreads records what the factory posts to and replies in Slack.
type fakeThreads struct {
	mu      sync.Mutex
	posts   []string
	replies []string
	failing bool
}

func (f *fakeThreads) Post(
	_ context.Context, text, threadTS string,
) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing {
		return "", "", assert.AnError
	}
	if threadTS != "" {
		f.replies = append(f.replies, threadTS+" "+text)
		return "C1", "1700.02", nil
	}
	f.posts = append(f.posts, text)
	return "C1", "1700.01", nil
}

func (f *fakeThreads) Reply(_ context.Context, text, threadTS string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies = append(f.replies, threadTS+" "+text)
}

func (f *fakeThreads) snapshot() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.posts...), append([]string(nil), f.replies...)
}

func alertEnv(
	t *testing.T,
) (jobEnv, *fakeThreads, *fakeAccounts) {
	t.Helper()
	threads := &fakeThreads{mu: sync.Mutex{}, posts: nil, replies: nil, failing: false}
	accounts := newFakeAccounts()
	all := []factory.Option{
		factory.WithAlertTrigger(alertSecret), factory.WithSentryHook(sentrySecret),
		factory.WithThreads(threads),
		factory.WithJobAccounts(accounts),
	}
	env := newJobEnvWith(t, true, "browser", all...)
	clean := func() {
		_, err := testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
		require.NoError(t, err)
		_, err = testDB.Exec(context.Background(), "DELETE FROM factory.routines")
		require.NoError(t, err)
	}
	clean()
	t.Cleanup(clean)
	env.saveRoutine(t, "nightly-maintenance-sweep", true, 0)
	return env, threads, accounts
}

func hmacHex(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func grafanaBody(t *testing.T, status, severity, routine, fingerprint string) string {
	t.Helper()
	labels := map[string]string{
		"alertname": "HostCPUHigh", "__alert_rule_uid__": "host-cpu-high",
		"severity": severity,
	}
	if routine != "" {
		labels["routine"] = routine
	}
	out, err := json.Marshal(map[string]any{
		"status": status,
		"alerts": []map[string]any{{
			"status": status, "labels": labels, "fingerprint": fingerprint,
			"annotations": map[string]string{"summary": "CPU above 80%"},
			"panelURL":    "https://grafana.example/d/x?viewPanel=1",
		}},
	})
	require.NoError(t, err)
	return string(out)
}

func postTrigger(t *testing.T, env jobEnv, body, signature string) int {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(env.app))
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		ts.URL+"/factory/routine-trigger", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("X-Grafana-Alerting-Signature", signature)
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	return resp.StatusCode
}

func fire(t *testing.T, env jobEnv, body string) int {
	t.Helper()
	return postTrigger(t, env, body, hmacHex(alertSecret, body))
}

type alertJob struct {
	key, context, channel, ts string
}

func alertJobs(t *testing.T) (int, alertJob) {
	t.Helper()
	var n int
	var j alertJob
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT count(*) FROM factory.jobs WHERE alert_key <> ''`).Scan(&n))
	if n == 0 {
		return 0, j
	}
	require.NoError(t, testDB.QueryRow(context.Background(), `
		SELECT alert_key, alert_context, slack_channel, slack_thread_ts
		FROM factory.jobs WHERE alert_key <> '' ORDER BY created_at LIMIT 1`,
	).Scan(&j.key, &j.context, &j.channel, &j.ts))
	return n, j
}

func TestTheTriggerChecksTheSignature(t *testing.T) {
	env, threads, _ := alertEnv(t)
	body := grafanaBody(t, "firing", "critical", "nightly-maintenance-sweep", "f1")

	assert.Equal(t, http.StatusUnauthorized, postTrigger(t, env, body, "deadbeef"))
	assert.Equal(t, http.StatusUnauthorized, postTrigger(t, env, body, ""))
	assert.Equal(t, http.StatusUnauthorized,
		postTrigger(t, env, body, hmacHex("other", body)))
	assert.Equal(t, http.StatusUnauthorized, postTrigger(t, env, body, "zz"))
	assert.Equal(t, http.StatusAccepted,
		postTrigger(t, env, body, "sha256="+hmacHex(alertSecret, body)))

	n, _ := alertJobs(t)
	assert.Equal(t, 1, n)
	posts, _ := threads.snapshot()
	assert.Len(t, posts, 1)
}

func TestTheTriggerIsOffWithoutASecret(t *testing.T) {
	env := newJobEnvWith(t, true, "browser")
	assert.Equal(t, http.StatusServiceUnavailable, fire(t, env, `{}`))
}

func TestTheTriggerRefusesBodiesItCannotUse(t *testing.T) {
	env, _, _ := alertEnv(t)
	assert.Equal(t, http.StatusBadRequest, fire(t, env, `not json`))
	assert.Equal(t, http.StatusBadRequest,
		fire(t, env, `{"routine":"nightly-maintenance-sweep"}`))
}

func TestACriticalAlertQueuesAJobAndPostsOnce(t *testing.T) {
	env, threads, _ := alertEnv(t)
	body := grafanaBody(t, "firing", "critical", "nightly-maintenance-sweep", "f1")

	assert.Equal(t, http.StatusAccepted, fire(t, env, body))
	assert.Equal(t, http.StatusAccepted, fire(t, env, body))

	n, job := alertJobs(t)
	assert.Equal(t, 1, n, "the same rule and fingerprint queue one job")
	assert.Equal(t, "host-cpu-high:f1", job.key)
	assert.Equal(t, "C1", job.channel)
	assert.Equal(t, "1700.01", job.ts)
	assert.Contains(t, job.context, `"summary":"CPU above 80%"`)
	assert.Contains(t, job.context, `"source":"https://grafana.example/d/x?viewPanel=1"`)
	posts, _ := threads.snapshot()
	require.Len(t, posts, 1, "a critical alert posts once")
	assert.Contains(t, posts[0], "host-cpu-high")
	assert.Contains(t, posts[0], "CPU above 80%")
}

func TestANonCriticalAlertOnlyQueuesTheJob(t *testing.T) {
	env, threads, _ := alertEnv(t)

	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "firing", "warning", "nightly-maintenance-sweep", "f2")))

	n, job := alertJobs(t)
	assert.Equal(t, 1, n)
	assert.Empty(t, job.ts)
	posts, replies := threads.snapshot()
	assert.Empty(t, posts)
	assert.Empty(t, replies)
}

func TestAnotherAlertForARoutineWithAnOpenJobIsAbsorbed(t *testing.T) {
	env, threads, _ := alertEnv(t)
	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "firing", "warning", "nightly-maintenance-sweep", "f1")))
	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "firing", "critical", "nightly-maintenance-sweep", "f9")))

	n, _ := alertJobs(t)
	assert.Equal(t, 1, n)
	posts, _ := threads.snapshot()
	assert.Empty(t, posts, "an absorbed alert posts nothing")
}

func TestAlertsThatNameNoUsableRoutineQueueNothing(t *testing.T) {
	env, threads, _ := alertEnv(t)
	for _, routine := range []string{"", "no-such-routine"} {
		assert.Equal(t, http.StatusAccepted, fire(t, env,
			grafanaBody(t, "firing", "critical", routine, "f1")))
	}
	env.saveRoutine(t, "nightly-maintenance-sweep", false, 0)
	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "firing", "critical", "nightly-maintenance-sweep", "f1")))
	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "resolved", "critical", "nightly-maintenance-sweep", "f1")))

	n, _ := alertJobs(t)
	assert.Zero(t, n)
	posts, _ := threads.snapshot()
	assert.Empty(t, posts)
}

func TestAFlatBodyFromPostHogQueuesAJob(t *testing.T) {
	env, threads, _ := alertEnv(t)
	body := `{"routine":"nightly-maintenance-sweep","rule":"ph-insight-7",` +
		`"fingerprint":"a","severity":"critical","summary":"Signups dropped",` +
		`"source":"https://eu.posthog.com/insights/7"}`

	assert.Equal(t, http.StatusAccepted, fire(t, env, body))

	n, job := alertJobs(t)
	assert.Equal(t, 1, n)
	assert.Equal(t, "ph-insight-7:a", job.key)
	posts, _ := threads.snapshot()
	assert.Len(t, posts, 1)
}

func TestACriticalAlertStillQueuesWhenSlackFails(t *testing.T) {
	env, threads, _ := alertEnv(t)
	threads.failing = true

	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "firing", "critical", "nightly-maintenance-sweep", "f1")))

	n, job := alertJobs(t)
	assert.Equal(t, 1, n)
	assert.Empty(t, job.ts)
}

func TestTheJobsProgressRepliesInTheAlertThread(t *testing.T) {
	env, threads, accounts := alertEnv(t)
	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "firing", "critical", "nightly-maintenance-sweep", "f1")))

	job := env.claim(t)
	require.NotNil(t, job)

	var userID string
	for _, acc := range accounts.accounts {
		userID = acc.userID
	}
	agent := asUser(domain.RoleAgent)
	agent.ID = userID
	session := mcpSessionOn(t, env.app, agent)

	got, err := callTool(t, session, "factory_job_alert", map[string]any{})
	require.NoError(t, err)
	assert.Contains(t, got["alert"], "host-cpu-high")

	out, err := callTool(t, session, "factory_job_progress",
		map[string]any{"text": "Root cause: a runaway <job>"})
	require.NoError(t, err)
	assert.Equal(t, true, out["posted"])

	_, err = callTool(t, session, "factory_job_progress", map[string]any{"text": " "})
	require.Error(t, err)

	complete(t, env, job.Id, true, "")

	_, replies := threads.snapshot()
	require.Len(t, replies, 3)
	assert.Equal(t, "1700.01 :hourglass_flowing_sand: The routine started.", replies[0])
	assert.Equal(t, "1700.01 Root cause: a runaway &lt;job&gt;", replies[1])
	assert.Equal(t, "1700.01 :white_check_mark: Resolved: Did it.", replies[2])
}

func TestAJobWithoutAThreadHasNoProgressToPost(t *testing.T) {
	env, threads, accounts := alertEnv(t)
	assert.Equal(t, http.StatusAccepted, fire(t, env,
		grafanaBody(t, "firing", "warning", "nightly-maintenance-sweep", "f1")))
	job := env.claim(t)
	require.NotNil(t, job)

	var userID string
	for _, acc := range accounts.accounts {
		userID = acc.userID
	}
	agent := asUser(domain.RoleAgent)
	agent.ID = userID
	session := mcpSessionOn(t, env.app, agent)

	out, err := callTool(t, session, "factory_job_progress", map[string]any{"text": "hi"})
	require.NoError(t, err)
	assert.Equal(t, false, out["posted"])

	complete(t, env, job.Id, false, "")
	_, replies := threads.snapshot()
	assert.Empty(t, replies)

	plain := mcpSessionOn(t, env.app, asUser(domain.RoleAgent))
	out, err = callTool(t, plain, "factory_job_progress", map[string]any{"text": "hi"})
	require.NoError(t, err)
	assert.Equal(t, false, out["posted"])
}

func TestASlackBotIsWiredForAlertThreads(t *testing.T) {
	assert.NotNil(t, newAppWith(true, "", factory.WithSlackBot("xoxb-test", "C1")))
}
