package factory_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/platform/factory"
)

const boardURL = "https://tools.example.com"

type fakeSlack struct {
	mu    sync.Mutex
	texts []string
}

func (f *fakeSlack) Notify(_ context.Context, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texts = append(f.texts, text)
}

func (f *fakeSlack) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.texts) == 0 {
		return ""
	}
	return f.texts[len(f.texts)-1]
}

func slackEnv(t *testing.T) (jobEnv, *fakeSlack) {
	t.Helper()
	slack := &fakeSlack{mu: sync.Mutex{}, texts: nil}
	return newJobEnvWith(t, true, "browser", factory.WithNotifier(slack, boardURL)), slack
}

func TestPairingARunnerIsNotPosted(t *testing.T) {
	_, slack := slackEnv(t)
	assert.Empty(t, slack.texts)
}

func TestAJobsPullRequestIsNotPosted(t *testing.T) {
	env, slack := slackEnv(t)
	task := env.newTask(t, "Fix the login")
	env.run(t, task.Id)
	job := env.claim(t)

	complete(t, env, job.Id, true, pullURL(5))

	assert.Empty(t, slack.texts)
}

func TestAFailedJobIsPostedWithOnlyTheFirstLineOfItsOutcome(t *testing.T) {
	env, slack := slackEnv(t)
	task := env.newTask(t, "Breaks")
	env.run(t, task.Id)
	job := env.claim(t)

	_, err := env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: job.Id, Succeeded: false, Outcome: "Tests failed.\nsecret log line",
	})
	require.NoError(t, err)

	assert.Contains(
		t,
		slack.last(),
		":x: A job failed on <"+boardURL+"/factory?task="+task.Id,
	)
	assert.Contains(t, slack.last(), "Tests failed.")
	assert.NotContains(t, slack.last(), "secret log line")
}

func TestASucceededJobWithoutAPullRequestNeedsYou(t *testing.T) {
	env, slack := slackEnv(t)
	task := env.newTask(t, "No pr")
	env.run(t, task.Id)
	job := env.claim(t)

	_, err := env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: job.Id, Succeeded: true, Outcome: "Left it on the Mac.",
	})
	require.NoError(t, err)

	assert.Contains(t, slack.last(), ":warning: A job finished with no pull request")
	assert.Contains(t, slack.last(), "which needs you: Left it on the Mac.")
}

func TestAnAlreadyFixedJobIsNotPosted(t *testing.T) {
	env, slack := slackEnv(t)
	task := env.newTask(t, "Gone")
	env.run(t, task.Id)
	job := env.claim(t)

	_, err := env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: job.Id, Succeeded: true, Outcome: "Already-fixed: it passes.",
	})
	require.NoError(t, err)

	assert.Empty(t, slack.texts)
}

func TestALostJobIsPosted(t *testing.T) {
	env, slack := slackEnv(t)
	task := env.newTask(t, "vanishes")
	env.run(t, task.Id)
	claimed := env.claim(t)
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.jobs SET last_check_in = now() - interval '6 minutes'
		 WHERE id = $1`, claimed.Id)
	require.NoError(t, err)

	_, err = env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)

	assert.Contains(
		t,
		slack.last(),
		":x: A job was lost on <"+boardURL+"/factory?task="+task.Id,
	)
	assert.Contains(t, slack.last(), "the runner stopped checking in")
}

func TestATitleOrOutcomeCannotMentionTheChannel(t *testing.T) {
	env, slack := slackEnv(t)
	task := env.newTask(t, "<!channel> look")
	env.run(t, task.Id)
	job := env.claim(t)

	_, err := env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: job.Id, Succeeded: false, Outcome: "<!everyone> & <@U123>",
	})
	require.NoError(t, err)

	text := slack.last()
	assert.NotContains(t, text, "<!channel>")
	assert.NotContains(t, text, "<!everyone>")
	assert.NotContains(t, text, "<@U123>")
	assert.True(t, strings.Contains(text, "&lt;!channel&gt; look"))
	assert.Contains(t, text, "&lt;!everyone&gt; &amp; &lt;@U123&gt;")
}

func TestAWebhookAddressIsAcceptedOnlyOverHTTPS(t *testing.T) {
	for _, url := range []string{
		"", "http://hooks.slack.com/x", "https://hooks.slack.com/x",
	} {
		env := newJobEnvWith(t, true, "browser", factory.WithSlack(url, boardURL))
		task := env.newTask(t, "quiet")
		env.run(t, task.Id)
		job := env.claim(t)
		complete(t, env, job.Id, true, pullURL(1))
	}
}

// waiting queues a job for a task and ages it by minutes plus half a minute,
// so the whole minutes reported stay stable while the test runs.
func (e jobEnv) waiting(t *testing.T, title string, minutes int) string {
	t.Helper()
	task := e.newTask(t, title)
	job := e.run(t, task.Id)
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.jobs SET created_at = now() - make_interval(mins => $2, secs => 30)
		 WHERE id = $1`, job.Id, minutes)
	require.NoError(t, err)
	return task.Id
}

// goOffline makes every runner last seen an hour ago; pairing counts as being seen.
func goOffline(t *testing.T) {
	t.Helper()
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.runners SET last_seen = now() - interval '1 hour'`)
	require.NoError(t, err)
}

func (f *fakeSlack) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.texts)
}

func TestAJobWaitingForAnOfflineRunnerIsPostedOnce(t *testing.T) {
	env, slack := slackEnv(t)
	goOffline(t)
	before := slack.count()
	taskID := env.waiting(t, "Stuck", 11)

	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before+1, slack.count())
	assert.Contains(t, slack.last(), ":zzz: No runner is online, and <"+boardURL+
		"/factory?task="+taskID+"|Stuck> has waited 11 minutes for one.")

	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before+1, slack.count(), "the same waiting job is announced once")
}

func TestAYoungJobOrAnEmptyQueueIsNotPosted(t *testing.T) {
	env, slack := slackEnv(t)
	goOffline(t)
	before := slack.count()
	require.NoError(t, env.app.CheckRunnerNow(context.Background()), "nothing queued")

	env.waiting(t, "Just queued", 9)
	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before, slack.count(), "ten minutes have not passed")
}

func TestAnOnlineRunnerMeansNothingIsOffline(t *testing.T) {
	env, slack := slackEnv(t)
	busy := env.newTask(t, "Running")
	env.run(t, busy.Id)
	env.claim(t)
	before := slack.count()
	env.waiting(t, "Waits its turn", 30)
	_, err := env.runner.Heartbeat(bearer(env.token), &factoryv1.HeartbeatRequest{})
	require.NoError(t, err)

	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before, slack.count(), "a busy runner is not an offline one")
}

func TestAnotherWaitingJobIsAnnouncedAfterTheFirstIsTaken(t *testing.T) {
	env, slack := slackEnv(t)
	goOffline(t)
	before := slack.count()
	env.waiting(t, "First", 20)
	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	require.Equal(t, before+1, slack.count())

	env.claim(t) // the first starts running; the queue empties
	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	env.waiting(t, "Second", 20)
	goOffline(t) // claiming counted as being seen
	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before+2, slack.count())
	assert.Contains(t, slack.last(), "Second")
}

func TestAnOnlineRunnerRunningNothingIsPostedOnceAndBannered(t *testing.T) {
	env, slack := slackEnv(t)
	before := slack.count()
	taskID := env.waiting(t, "Ignored", 16)
	_, err := env.runner.Heartbeat(bearer(env.token), &factoryv1.HeartbeatRequest{})
	require.NoError(t, err)

	list, err := env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	assert.True(t, list.QueueStalled)

	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before+1, slack.count())
	assert.Contains(t, slack.last(), ":warning: A runner is online but nothing is "+
		"running, and <"+boardURL+"/factory?task="+taskID+
		"|Ignored> has waited 16 minutes.")
	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before+1, slack.count(), "announced once")

	env.claim(t)
	list, err = env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	assert.False(t, list.QueueStalled, "a running job clears the banner")
}

func TestAYoungQueuedJobIsNotAStall(t *testing.T) {
	env, slack := slackEnv(t)
	before := slack.count()
	env.waiting(t, "Fresh", 14)
	_, err := env.runner.Heartbeat(bearer(env.token), &factoryv1.HeartbeatRequest{})
	require.NoError(t, err)

	list, err := env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	assert.False(t, list.QueueStalled)
	require.NoError(t, env.app.CheckRunnerNow(context.Background()))
	assert.Equal(t, before, slack.count())
}
