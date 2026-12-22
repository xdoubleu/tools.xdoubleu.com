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
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/kit/testhelper"
	"tools.xdoubleu.com/internal/platform/factory"
	"tools.xdoubleu.com/internal/platform/factory/githubapp"
)

const webhookSecret = "hook-secret"

func sign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func pullEvent(t *testing.T, action string, merged bool, body string) string {
	t.Helper()
	payload := map[string]any{
		"action": action,
		"pull_request": map[string]any{
			"html_url": pullURL(7), "body": body, "merged": merged,
			"merge_commit_sha": "hooksha",
		},
	}
	out, err := json.Marshal(payload)
	require.NoError(t, err)
	return string(out)
}

// deliver posts a webhook delivery to the factory and returns the status.
func deliver(
	t *testing.T, env jobEnv, event, body, signature string,
) int {
	t.Helper()
	ts := httptest.NewServer(testhelper.BuildMux(env.app))
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		ts.URL+"/factory/github-webhook", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("X-GitHub-Event", event)
	req.Header.Set("X-Hub-Signature-256", signature)
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	return resp.StatusCode
}

func webhookEnv(t *testing.T) jobEnv {
	t.Helper()
	secret := factory.WithGitHubWebhookSecret(webhookSecret)
	return newJobEnvWith(t, true, "browser", secret)
}

func TestAMergeWebhookMovesTheLinkedTaskToTesting(t *testing.T) {
	env := webhookEnv(t)
	task := env.newTask(t, "hooked")
	env.putInReview(t, task.Id)
	body := pullEvent(t, "closed", true, "Task: hooked ("+task.Id+")\n\nbody")

	status := deliver(t, env, "pull_request", body, sign(webhookSecret, body))

	assert.Equal(t, http.StatusNoContent, status)
	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, got.Task.Status)
	require.Len(t, got.Comments, 1)
	assert.Contains(t, got.Comments[0].Body, "was merged: "+pullURL(7))
}

func TestAMergeWebhookMovesEveryLinkedTaskToTesting(t *testing.T) {
	env := webhookEnv(t)
	first := env.newTask(t, "hooked one")
	second := env.newTask(t, "hooked two")
	env.putInReview(t, first.Id)
	env.putInReview(t, second.Id)
	body := pullEvent(t, "closed", true,
		"Task: one ("+first.Id+")\nTask: two ("+second.Id+")\n\nbody")

	status := deliver(t, env, "pull_request", body, sign(webhookSecret, body))

	assert.Equal(t, http.StatusNoContent, status)
	for _, id := range []string{first.Id, second.Id} {
		got := env.task(t, id)
		assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, got.Task.Status)
	}
}

func TestAWebhookWithABadSignatureChangesNothing(t *testing.T) {
	env := webhookEnv(t)
	task := env.newTask(t, "forged")
	env.putInReview(t, task.Id)
	body := pullEvent(t, "closed", true, "Task: forged ("+task.Id+")")

	for _, signature := range []string{
		"", "sha256=zz", sign("other-secret", body),
		strings.TrimPrefix(sign(webhookSecret, body), "sha256="),
	} {
		assert.Equal(t, http.StatusUnauthorized,
			deliver(t, env, "pull_request", body, signature))
	}
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW,
		env.task(t, task.Id).Task.Status)
}

func TestOtherWebhookEventsAreAcknowledgedAndIgnored(t *testing.T) {
	env := webhookEnv(t)
	task := env.newTask(t, "ignored")
	env.putInReview(t, task.Id)
	link := "Task: ignored (" + task.Id + ")"

	for _, tc := range []struct{ event, body string }{
		{"ping", `{"zen":"keep it logically awesome"}`},
		{"pull_request", pullEvent(t, "closed", false, link)},
		{"pull_request", pullEvent(t, "opened", false, link)},
		{"pull_request", `{"action":"closed","pull_request":{"merged":true,"body":null}}`},
	} {
		assert.Equal(t, http.StatusNoContent,
			deliver(t, env, tc.event, tc.body, sign(webhookSecret, tc.body)))
	}
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW,
		env.task(t, task.Id).Task.Status)
}

func TestAMalformedSignedWebhookIsABadRequest(t *testing.T) {
	env := webhookEnv(t)
	body := "{not json"

	assert.Equal(t, http.StatusBadRequest,
		deliver(t, env, "pull_request", body, sign(webhookSecret, body)))
}

func TestTheWebhookIsOffWithoutASecret(t *testing.T) {
	env := newJobEnvWith(t, true, "browser")
	body := pullEvent(t, "closed", true, "no link")

	assert.Equal(t, http.StatusServiceUnavailable,
		deliver(t, env, "pull_request", body, sign("", body)))
}

func TestAMergeWebhookStillFollowsAPullRequestLinkedByUUID(t *testing.T) {
	env := webhookEnv(t)
	task := env.newTask(t, "legacy")
	env.putInReview(t, task.Id)
	key := taskKey(t, task.Id)
	body := pullEvent(t, "closed", true, "Task: legacy ("+key.String()+")\n\nbody")

	status := deliver(t, env, "pull_request", body, sign(webhookSecret, body))

	assert.Equal(t, http.StatusNoContent, status)
	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, got.Task.Status)
}

func titledEvent(t *testing.T, action, state string, merged bool, title string) string {
	t.Helper()
	out, err := json.Marshal(map[string]any{
		"action": action,
		"pull_request": map[string]any{
			"html_url": pullURL(7), "title": title, "body": "no link here",
			"state": state, "merged": merged, "merge_commit_sha": "hooksha",
			"head": map[string]any{"ref": "agent/some-branch"},
		},
	})
	require.NoError(t, err)
	return string(out)
}

func (e jobEnv) moveTo(t *testing.T, id string, status factoryv1.TaskStatus) {
	t.Helper()
	_, err := e.tasks.MoveTask(context.Background(),
		&factoryv1.MoveTaskRequest{Id: id, Status: status})
	require.NoError(t, err)
}

func TestAPullRequestNamingATaskInItsTitleMovesItThroughReviewToTesting(t *testing.T) {
	env := webhookEnv(t)
	task := env.newTask(t, "shipped by hand")
	env.moveTo(t, task.Id, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS)
	title := "Do it (" + task.Id + ")"

	open := titledEvent(t, "opened", "open", false, title)
	assert.Equal(t, http.StatusNoContent,
		deliver(t, env, "pull_request", open, sign(webhookSecret, open)))
	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW, got.Task.Status)
	assert.Equal(t, pullURL(7), got.Task.PrUrl)

	merged := titledEvent(t, "closed", "closed", true, title)
	assert.Equal(t, http.StatusNoContent,
		deliver(t, env, "pull_request", merged, sign(webhookSecret, merged)))
	got = env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING, got.Task.Status)
	assert.Equal(t, pullURL(7), got.Task.PrUrl)
}

func TestAClosedUnmergedPullRequestOnlyCommentsOnItsTask(t *testing.T) {
	env := webhookEnv(t)
	task := env.newTask(t, "abandoned")
	env.putInReview(t, task.Id)
	title := "Do it (" + task.Id + ")"

	closed := titledEvent(t, "closed", "closed", false, title)
	assert.Equal(t, http.StatusNoContent,
		deliver(t, env, "pull_request", closed, sign(webhookSecret, closed)))

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW, got.Task.Status)
	require.Len(t, got.Comments, 1)
	assert.Contains(t, got.Comments[0].Body, "closed without merging")
}

func TestTheSweepMovesAMergedPullRequestNamedInItsBranchToTesting(t *testing.T) {
	env, gh := githubEnv(t)
	task := env.newTask(t, "stuck")
	env.putInReview(t, task.Id)
	gh.merged = append(gh.merged, githubapp.MergedPullRequest{
		URL: pullURL(9), Title: "unrelated",
		Branch: "agent/" + strings.ToLower(strings.ReplaceAll(task.Id, "-", "")) + "-stuck",
		Body:   "", MergeSHA: "abc",
	})

	require.NoError(t, env.poll(t))

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_TESTING,
		env.task(t, task.Id).Task.Status)
}

func statusEvent(sha, state, context string) string {
	out, _ := json.Marshal(map[string]any{
		"sha": sha, "state": state, "context": context,
		"repository": map[string]any{
			"name": "repo", "owner": map[string]any{"login": "owner"},
		},
	})
	return string(out)
}

func ciRunEvent(sha, conclusion, name string) string {
	out, _ := json.Marshal(map[string]any{
		"action": "completed",
		"workflow_run": map[string]any{
			"name": name, "event": "pull_request", "conclusion": conclusion,
			"head_sha": sha, "head_branch": "agent/x",
			"actor": map[string]any{"type": "User"},
		},
		"repository": map[string]any{
			"name": "repo", "owner": map[string]any{"login": "owner"},
		},
	})
	return string(out)
}

func outcomeCount(t *testing.T, outcome string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() != "factory_ci_comparisons_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "outcome" && l.GetValue() == outcome {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func TestLocalCIAndCIPassAreComparedOncePerCommit(t *testing.T) {
	env := webhookEnv(t)
	send := func(event, body string) {
		t.Helper()
		assert.Equal(t, http.StatusNoContent,
			deliver(t, env, event, body, sign(webhookSecret, body)))
	}
	agree, green, red := outcomeCount(t, "agree"), outcomeCount(t, "false_green"),
		outcomeCount(t, "false_red")

	send("status", statusEvent("sha-a", "pending", "local-ci"))
	send("status", statusEvent("sha-a", "success", "other"))
	send("status", statusEvent("sha-a", "success", "local-ci"))
	assert.InDelta(t, agree, outcomeCount(t, "agree"), 0, "no ci-pass yet")
	send("workflow_run", ciRunEvent("sha-a", "success", "Main Workflow"))
	send("workflow_run", ciRunEvent("sha-a", "failure", "Main Workflow"))
	assert.InDelta(t, agree+1, outcomeCount(t, "agree"), 0)
	assert.InDelta(t, green, outcomeCount(t, "false_green"), 0, "a rerun is not recounted")

	send("workflow_run", ciRunEvent("sha-b", "failure", "Main Workflow"))
	send("workflow_run", ciRunEvent("sha-b", "success", "Other"))
	send("status", statusEvent("sha-b", "success", "local-ci"))
	assert.InDelta(t, green+1, outcomeCount(t, "false_green"), 0)

	send("status", statusEvent("sha-c", "failure", "local-ci"))
	send("workflow_run", ciRunEvent("sha-c", "success", "Main Workflow"))
	assert.InDelta(t, red+1, outcomeCount(t, "false_red"), 0)

	bad := "{"
	assert.Equal(t, http.StatusBadRequest,
		deliver(t, env, "status", bad, sign(webhookSecret, bad)))

	// A NUL byte makes Postgres reject the row.
	nul := statusEvent("sha\x00", "success", "local-ci")
	assert.Equal(t, http.StatusInternalServerError,
		deliver(t, env, "status", nul, sign(webhookSecret, nul)))
	nul = ciRunEvent("sha\x00", "success", "Main Workflow")
	assert.Equal(t, http.StatusInternalServerError,
		deliver(t, env, "workflow_run", nul, sign(webhookSecret, nul)))
}
