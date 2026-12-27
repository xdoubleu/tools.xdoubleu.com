package factory_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factory "tools.xdoubleu.com/apps/factory/api"
	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/identity/agentaccounts"
)

// fakeTokens stands in for the job token signer, which has tests of its own.
type fakeTokens struct {
	mu      sync.Mutex
	allowed map[uuid.UUID][]string
}

func (f *fakeTokens) Issue(jobID uuid.UUID, permissions ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.allowed[jobID] = permissions
	return "token-" + jobID.String(), nil
}

// allows is what the job's token lets it do.
func (f *fakeTokens) allows(jobID string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.allowed[uuid.MustParse(jobID)]
}

// fakeAccounts stands in for the agent account store, which has tests of its own.
type fakeAccounts struct {
	mu       sync.Mutex
	accounts map[uuid.UUID]*accountOf
}

type accountOf struct {
	userID string
	taskID uuid.UUID
	active bool
	owner  string
}

func newFakeAccounts() *fakeAccounts {
	return &fakeAccounts{mu: sync.Mutex{}, accounts: map[uuid.UUID]*accountOf{}}
}

// before gives the job an account, as one claimed before the tokens has.
func (f *fakeAccounts) before(t *testing.T, job *factoryv1.ClaimedJob) accountOf {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	acc := &accountOf{
		userID: uuid.NewString(), taskID: taskKey(t, job.TaskId), active: true,
		owner: "human:" + adminID,
	}
	f.accounts[uuid.MustParse(job.Id)] = acc
	return *acc
}

func (f *fakeAccounts) RevokeForJob(_ context.Context, jobID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if acc, ok := f.accounts[jobID]; ok {
		acc.active = false
	}
	return nil
}

func (f *fakeAccounts) ActiveJobs(context.Context) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []uuid.UUID{}
	for id, acc := range f.accounts {
		if acc.active {
			out = append(out, id)
		}
	}
	return out, nil
}

// ScopeOf keeps the scope of a revoked account, like the store.
func (f *fakeAccounts) ScopeOf(
	_ context.Context, userID uuid.UUID,
) (*agentaccounts.Scope, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for jobID, acc := range f.accounts {
		if acc.userID == userID.String() {
			return &agentaccounts.Scope{JobID: jobID, TaskID: acc.taskID}, nil
		}
	}
	return nil, nil //nolint:nilnil // not scoped
}

// OwnerNames names the person in created_by as its id, like a store would a
// display name; the factory itself has none.
func (f *fakeAccounts) OwnerNames(
	_ context.Context, userIDs []uuid.UUID,
) (map[uuid.UUID]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[uuid.UUID]string{}
	for _, acc := range f.accounts {
		for _, id := range userIDs {
			if acc.userID == id.String() {
				out[id] = strings.TrimPrefix(acc.owner, "human:")
				if !strings.HasPrefix(acc.owner, "human:") {
					out[id] = ""
				}
			}
		}
	}
	return out, nil
}

// PersonNames names a person as their ID.
func (f *fakeAccounts) PersonNames(
	_ context.Context, userIDs []string,
) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range userIDs {
		out[id] = id
	}
	return out, nil
}

var _ factory.JobAccounts = (*fakeAccounts)(nil)

// of is the account the job has, failing the test if it has none.
func (f *fakeAccounts) of(t *testing.T, jobID string) accountOf {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	acc, ok := f.accounts[uuid.MustParse(jobID)]
	require.True(t, ok, "job %s has no account", jobID)
	return *acc
}

func accountsEnv(t *testing.T) (jobEnv, *fakeTokens, *fakeAccounts) {
	t.Helper()
	tokens := &fakeTokens{mu: sync.Mutex{}, allowed: map[uuid.UUID][]string{}}
	accounts := newFakeAccounts()
	return newJobEnvWith(t, true, "browser", factory.WithJobTokens(tokens),
		factory.WithJobAccounts(accounts)), tokens, accounts
}

// jobUser is the caller a job's token, or its account from before, resolves to.
func jobUser(id string) *domain.User {
	return &domain.User{
		ID: id, Email: "", Role: domain.RoleAgent,
		AppAccess: []string{"factory"}, WriteAccess: []string{"factory"},
		PrincipalID: "", HasMFA: false, DisplayName: "", Program: false,
	}
}

func TestAClaimedJobGetsATokenOfItsOwn(t *testing.T) {
	env, tokens, _ := accountsEnv(t)
	env.run(t, env.newTask(t, "gets a token").Id)

	claimed := env.claim(t)
	assert.Equal(t, "token-"+claimed.Id, claimed.McpToken)
	assert.Equal(t, []string{"factory:write"}, tokens.allows(claimed.Id))
}

func TestWithoutJobTokensAClaimedJobHasNone(t *testing.T) {
	env := browserJobEnv(t)
	env.run(t, env.newTask(t, "no tokens").Id)
	assert.Empty(t, env.claim(t).McpToken)
}

func TestARunnerFromBeforeTheTokensGetsNoJob(t *testing.T) {
	env, _, _ := accountsEnv(t)
	task := env.newTask(t, "waits for the update")
	env.run(t, task.Id)

	_, err := env.runner.ClaimJob(bearer(env.token), &factoryv1.ClaimJobRequest{})
	assert.Equal(t, connect.CodeFailedPrecondition, code(err))
	assert.Equal(t, task.Id, env.claim(t).TaskId, "still there for a newer runner")
}

func TestAJobRunsOnlyUntilItEnds(t *testing.T) {
	env, _, _ := accountsEnv(t)
	running := func(jobID string) bool {
		got, err := env.app.JobRunning(t.Context(), uuid.MustParse(jobID))
		require.NoError(t, err)
		return got
	}

	done := env.newTask(t, "completes")
	env.run(t, done.Id)
	first := env.claim(t)
	assert.True(t, running(first.Id))
	_, err := env.runner.CompleteJob(bearer(env.token),
		&factoryv1.CompleteJobRequest{JobId: first.Id, Succeeded: true})
	require.NoError(t, err)
	assert.False(t, running(first.Id))

	stopped := env.newTask(t, "stops")
	env.run(t, stopped.Id)
	second := env.claim(t)
	_, err = env.stop(t, stopped.Id)
	require.NoError(t, err)
	assert.False(t, running(second.Id))

	assert.False(t, running(uuid.NewString()), "a job nobody knows")
}

func TestAnAccountFromBeforeTheTokensStillEndsWithItsJob(t *testing.T) {
	env, _, accounts := accountsEnv(t)
	task := env.newTask(t, "claimed before")
	env.run(t, task.Id)
	job := env.claim(t)
	accounts.before(t, job)
	_, err := env.runner.CompleteJob(bearer(env.token),
		&factoryv1.CompleteJobRequest{JobId: job.Id, Succeeded: true})
	require.NoError(t, err)
	assert.False(t, accounts.of(t, job.Id).active)

	// One whose job ended without that is noticed on the next read.
	other := env.newTask(t, "orphan")
	env.run(t, other.Id)
	orphan := env.claim(t)
	accounts.before(t, orphan)
	_, err = testDB.Exec(context.Background(),
		`UPDATE factory.jobs SET status = 'failed', finished_at = now()
		 WHERE id = $1`, orphan.Id)
	require.NoError(t, err)
	require.True(t, accounts.of(t, orphan.Id).active)
	env.task(t, task.Id)
	assert.False(t, accounts.of(t, orphan.Id).active)
}

type brokenTokens struct{}

func (brokenTokens) Issue(uuid.UUID, ...string) (string, error) {
	return "", errors.New("the key is gone")
}

func TestAJobThatCannotHaveATokenIsFailedNotRun(t *testing.T) {
	env := newJobEnvWith(t, true, "browser", factory.WithJobTokens(brokenTokens{}))
	task := env.newTask(t, "no identity")
	env.run(t, task.Id)

	_, err := env.runner.ClaimJob(bearer(env.token),
		&factoryv1.ClaimJobRequest{TakesJobToken: true})
	require.Error(t, err)

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, got.Task.Status)
	require.Len(t, got.Jobs, 1)
	assert.Equal(t, factoryv1.JobStatus_JOB_STATUS_FAILED, got.Jobs[0].Status)
	require.Len(t, got.Comments, 1)
	assert.Contains(t, got.Comments[0].Body, "Could not create the job's token")
}

func TestAJobAccountSeesAndActsOnItsOwnTaskOnly(t *testing.T) {
	env, _, _ := accountsEnv(t)
	mine := env.newTask(t, "my task")
	other := env.newTask(t, "someone else's task")
	env.run(t, mine.Id)
	claimed := env.claim(t)
	session := mcpSessionOn(t, env.app, jobUser(claimed.Id))

	// The board holds both, but the job sees its own task only.
	list, err := callTool(t, session, "factory_list_tasks", map[string]any{})
	require.NoError(t, err)
	tasks, ok := list["tasks"].([]any)
	require.True(t, ok)
	require.Len(t, tasks, 1)
	assert.Equal(t, mine.Id, str(t, tasks[0], "id"))

	got, err := callTool(t, session, "factory_get_task", map[string]any{"id": mine.Id})
	require.NoError(t, err)
	assert.Equal(t, "my task", str(t, got, "task", "title"))

	// Another task answers like one that doesn't exist.
	_, errOther := callTool(t, session, "factory_get_task", map[string]any{"id": other.Id})
	_, errNone := callTool(t, session, "factory_get_task",
		map[string]any{"id": uuid.NewString()})
	require.Error(t, errOther)
	require.Error(t, errNone)
	assert.Equal(t, errNone.Error(), errOther.Error())

	// Comments: its own task, and the comment names the job's account.
	_, err = callTool(t, session, "factory_comment_task",
		map[string]any{"task_id": mine.Id, "body": "Working on it."})
	require.NoError(t, err)
	comments := env.task(t, mine.Id).Comments
	require.Len(t, comments, 1)
	assert.Equal(t, "agent:"+claimed.Id+" (agent of "+adminID+")", comments[0].Author)
	_, err = callTool(t, session, "factory_comment_task",
		map[string]any{"task_id": other.Id, "body": "Nope."})
	require.Error(t, err)
	assert.Empty(t, env.task(t, other.Id).Comments)

	// It can't move tasks, its own included; the factory does that.
	_, err = callTool(t, session, "factory_move_task",
		map[string]any{"id": mine.Id, "status": "done"})
	require.Error(t, err)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS,
		env.task(t, mine.Id).Task.Status)

	// Nor edit tasks or move them in bulk.
	_, err = callTool(t, session, "factory_update_task",
		map[string]any{"id": mine.Id, "title": "Renamed"})
	require.Error(t, err)
	_, err = callTool(t, session, "factory_move_tasks",
		map[string]any{"ids": []string{mine.Id}, "status": "done"})
	require.Error(t, err)
	assert.Equal(t, "my task", env.task(t, mine.Id).Task.Title)

	// It can file new tasks straight into Ready, as a sandbox bug.
	made, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": seededRepoID(t), "title": "Sandbox: follow-up",
		"body": "Found on the way.",
	})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_READY", str(t, made, "task", "status"))

	// With labels or a status of its own it files what it asked for, in Backlog.
	made, err = callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": seededRepoID(t), "title": "Canary", "labels": []string{"pentest-canary"},
		"status": "ready",
	})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_BACKLOG", str(t, made, "task", "status"))
	taskJSON, ok := made["task"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{"pentest-canary"}, taskJSON["labels"])
}

func TestAnAgentAccountMadeByAPersonStillSeesTheWholeBoard(t *testing.T) {
	env, _, _ := accountsEnv(t)
	a := env.newTask(t, "first")
	b := env.newTask(t, "second")
	session := mcpSessionOn(t, env.app, asUser(domain.RoleAgent))

	list, err := callTool(t, session, "factory_list_tasks", map[string]any{})
	require.NoError(t, err)
	tasks, ok := list["tasks"].([]any)
	require.True(t, ok)
	ids := []string{str(t, tasks[0], "id"), str(t, tasks[1], "id")}
	assert.ElementsMatch(t, []string{a.Id, b.Id}, ids)

	_, err = callTool(t, session, "factory_move_task",
		map[string]any{"id": a.Id, "status": "in_progress"})
	require.NoError(t, err)
}

func TestAJobAccountStaysConfinedAfterItsJobEnds(t *testing.T) {
	env, _, accounts := accountsEnv(t)
	mine := env.newTask(t, "mine")
	other := env.newTask(t, "not mine")
	env.run(t, mine.Id)
	claimed := env.claim(t)
	before := accounts.before(t, claimed)
	_, err := env.runner.CompleteJob(bearer(env.token),
		&factoryv1.CompleteJobRequest{JobId: claimed.Id, Succeeded: true})
	require.NoError(t, err)

	// A request already past authentication when the job ended is not widened
	// into a person's agent account.
	for _, id := range []string{claimed.Id, before.userID} {
		session := mcpSessionOn(t, env.app, jobUser(id))
		_, err = callTool(t, session, "factory_get_task", map[string]any{"id": other.Id})
		require.Error(t, err)
		_, err = callTool(t, session, "factory_move_task",
			map[string]any{"id": other.Id, "status": "done"})
		require.Error(t, err)
	}
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
		env.task(t, other.Id).Task.Status)
}

func TestARoutineJobGetsAnAccountWithoutATaskScope(t *testing.T) {
	env, tokens, _ := accountsEnv(t)
	env.saveRoutine(t, "sweep", false, 0)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
		require.NoError(t, err)
		_, err = testDB.Exec(context.Background(), "DELETE FROM factory.routines")
		require.NoError(t, err)
	})
	task := env.newTask(t, "on the board")
	_, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "sweep", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	claimed := env.claim(t)
	require.Equal(t, "sweep", claimed.Routine)
	assert.Equal(t, []string{"factory:write", "observability:read"},
		tokens.allows(claimed.Id))

	session := mcpSessionOn(t, env.app, jobUser(claimed.Id))

	// It reads and comments across the board and files a routine-found task in Ready...
	list, err := callTool(t, session, "factory_list_tasks", map[string]any{})
	require.NoError(t, err)
	tasks, ok := list["tasks"].([]any)
	require.True(t, ok)
	ids := []string{}
	for i := range tasks {
		ids = append(ids, str(t, tasks[i], "id"))
	}
	assert.Contains(t, ids, task.Id)
	assert.Greater(t, len(ids), 1, "a routine sees the board, not one task")
	_, err = callTool(t, session, "factory_comment_task",
		map[string]any{"task_id": task.Id, "body": "Seen again."})
	require.NoError(t, err)
	made, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": seededRepoID(t), "title": "Found by the sweep",
	})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_READY", str(t, made, "task", "status"))
	taskJSON, ok := made["task"].(map[string]any)
	require.True(t, ok)
	labels, ok := taskJSON["labels"].([]any)
	require.True(t, ok)
	assert.Contains(t, labels, "routine-found")

	// It may move a card into Testing or Done for the hygiene pass...
	moved, err := callTool(t, session, "factory_move_task",
		map[string]any{"id": task.Id, "status": "testing"})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_TESTING", str(t, moved, "task", "status"))
	moved, err = callTool(t, session, "factory_move_task",
		map[string]any{"id": task.Id, "status": "done"})
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_DONE", str(t, moved, "task", "status"))

	// ...but not to Ready, and it can't edit a task, nor run or change its own
	// routine.
	for name, args := range map[string]map[string]any{
		"factory_move_task":      {"id": task.Id, "status": "ready"},
		"factory_update_task":    {"id": task.Id, "title": "Renamed"},
		"factory_run_routine":    {"name": "sweep", "repo_id": seededRepoID(t)},
		"factory_delete_routine": {"name": "sweep", "repo_id": seededRepoID(t)},
		"factory_set_routine": {
			"name": "sweep", "repo_id": seededRepoID(t), "enabled": true,
		},
	} {
		_, err = callTool(t, session, name, args)
		require.Error(t, err, name)
	}
	_, err = callTool(t, session, "factory_move_tasks",
		map[string]any{"ids": []string{task.Id}, "status": "ready"})
	require.Error(t, err, "a bulk move follows the same rule")
	assert.Equal(t, "on the board", env.task(t, task.Id).Task.Title)
}

func TestARoutineJobManagesOtherRoutinesAndIsNamedInTheNotice(t *testing.T) {
	env, _, _ := accountsEnv(t)
	env.saveRoutine(t, "sweep", false, 0)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(), "DELETE FROM factory.jobs")
		require.NoError(t, err)
		_, err = testDB.Exec(context.Background(), "DELETE FROM factory.routines")
		require.NoError(t, err)
	})
	_, err := env.tasks.RunRoutine(context.Background(),
		&factoryv1.RunRoutineRequest{Name: "sweep", RepoId: seededRepoID(t)})
	require.NoError(t, err)
	claimed := env.claim(t)
	session := mcpSessionOn(t, env.app, jobUser(claimed.Id))

	listed, err := callTool(t, session, "factory_list_routines", nil)
	require.NoError(t, err)
	assert.Equal(t, "sweep", str(t, listed, "routines", 0, "name"))

	_, err = callTool(t, session, "factory_set_routine", map[string]any{
		"name": "other", "repo_id": seededRepoID(t),
		"enabled": false, "interval_minutes": 60,
	})
	require.NoError(t, err)
	var by string
	require.NoError(t, testDB.QueryRow(context.Background(),
		`SELECT updated_by FROM factory.routines WHERE name = 'other'`).Scan(&by))
	assert.Equal(t, "agent:"+claimed.Id, by)

	ran, err := callTool(t, session, "factory_run_routine",
		map[string]any{"name": "other", "repo_id": seededRepoID(t)})
	require.NoError(t, err)
	assert.Equal(t, "other", str(t, ran, "job", "routine"))

	_, err = callTool(t, session, "factory_delete_routine",
		map[string]any{"name": "other", "repo_id": seededRepoID(t)})
	require.NoError(t, err)
}

func TestAnAgentsActionsShowTheirOwner(t *testing.T) {
	env, _, _ := accountsEnv(t)
	task := env.newTask(t, "attributed")
	env.run(t, task.Id)
	claimed := env.claim(t)
	jobAgent := "agent:" + claimed.Id
	stranger := "agent:" + uuid.NewString()
	for _, author := range []string{jobAgent, stranger, "human:someone"} {
		_, err := testDB.Exec(context.Background(),
			`INSERT INTO factory.task_comments (task_id, author, body)
			 VALUES ($1, $2, 'hi')`, taskKey(t, task.Id), author)
		require.NoError(t, err)
	}

	got := map[string]bool{}
	for _, c := range env.task(t, task.Id).Comments {
		got[c.Author] = true
	}
	assert.True(t, got[jobAgent+" (agent of "+adminID+")"], got)
	assert.True(t, got[stranger+" (agent of unknown owner)"], got)
	assert.True(t, got["human:someone"], got)
}

func TestAJobSlicesItsTaskWithInheritedLabelsAndDependencies(t *testing.T) {
	env, _, _ := accountsEnv(t)
	autoPickup(t, true)
	parent := env.newLabelledTask(t, "big feature", "epic:big")
	env.run(t, parent.Id)
	claimed := env.claim(t)
	session := mcpSessionOn(t, env.app, jobUser(claimed.Id))
	slice := func(title, status string, deps ...string) (map[string]any, error) {
		return callTool(t, session, "factory_create_task", map[string]any{
			"repo_id": seededRepoID(t), "title": title, "body": "Do it.",
			"slice": true, "status": status, "labels": []string{"bug", "web"},
			"depends_on": deps,
		})
	}

	first, err := slice("slice one", "ready")
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_READY", str(t, first, "task", "status"))
	firstTask, ok := first["task"].(map[string]any)
	require.True(t, ok)
	assert.ElementsMatch(t, []any{"epic:big", "web"}, firstTask["labels"])

	// A slice filed without a status still starts in Ready, never Backlog.
	unset, err := slice("slice unset", "", str(t, first, "task", "id"))
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_READY", str(t, unset, "task", "status"))

	// A later Ready slice needs its dependency.
	_, err = slice("slice two", "ready")
	require.Error(t, err)
	second, err := slice("slice two", "ready", str(t, first, "task", "id"))
	require.NoError(t, err)
	assert.Equal(t, "TASK_STATUS_READY", str(t, second, "task", "status"))
	body := env.task(t, str(t, second, "task", "id")).Task.Body
	assert.Contains(t, body, "Depends on: "+str(t, first, "task", "id"))

	// Pickup passes it by until the first slice is merged.
	_, err = testDB.Exec(context.Background(),
		`UPDATE factory.tasks SET status = 'backlog' WHERE number = $1`,
		taskNumber(t, str(t, first, "task", "id")))
	require.NoError(t, err)
	_, err = env.runner.CompleteJob(bearer(env.token), &factoryv1.CompleteJobRequest{
		JobId: claimed.Id, Succeeded: false, Outcome: "Split into slices.",
	})
	require.NoError(t, err)
	assert.Nil(t, env.claim(t))
	env.assertSkipped(t, seeded{
		id: "", number: taskNumber(t, str(t, second, "task", "id")),
	}, "depends on")
}
