package factory_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factory "tools.xdoubleu.com/apps/factory/api"
	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/identity/agentaccounts"
)

// fakeAccounts stands in for the agent account store: the factory only knows it
// through factory.JobAccounts, and the store itself is tested against its own
// tables in platform/api/identity/agentaccounts.
type fakeAccounts struct {
	mu       sync.Mutex
	accounts map[uuid.UUID]*accountOf
}

type accountOf struct {
	userID   string
	clientID string
	name     string
	taskID   uuid.UUID
	active   bool
	owner    string
}

func newFakeAccounts() *fakeAccounts {
	return &fakeAccounts{mu: sync.Mutex{}, accounts: map[uuid.UUID]*accountOf{}}
}

func (f *fakeAccounts) CreateForJob(
	_ context.Context, createdBy, name string, scope agentaccounts.Scope,
) (*agentaccounts.Account, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, taken := f.accounts[scope.JobID]; taken {
		return nil, "", errors.New("a job has at most one account")
	}
	acc := &accountOf{
		userID: uuid.NewString(), clientID: "agent-" + uuid.NewString(),
		name: name, taskID: scope.TaskID, active: true, owner: createdBy,
	}
	f.accounts[scope.JobID] = acc
	account := &agentaccounts.Account{
		ID: uuid.New(), Name: name, UserID: uuid.MustParse(acc.userID),
		ClientID: acc.clientID, CreatedBy: "", CreatedAt: time.Time{},
		RevokedAt: nil, JobID: &scope.JobID, TaskID: &scope.TaskID,
		AppAccess: nil, WriteAccess: nil,
	}
	return account, "secret-" + acc.clientID, nil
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

func (f *fakeAccounts) UserForJob(
	_ context.Context, jobID uuid.UUID,
) (uuid.UUID, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	acc, ok := f.accounts[jobID]
	if !ok {
		return uuid.Nil, false, nil
	}
	return uuid.MustParse(acc.userID), true, nil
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

func accountsEnv(t *testing.T) (jobEnv, *fakeAccounts) {
	t.Helper()
	accounts := newFakeAccounts()
	return newJobEnvWith(t, true, "browser", factory.WithJobAccounts(accounts)), accounts
}

func TestAClaimedJobGetsItsOwnAgentAccount(t *testing.T) {
	env, accounts := accountsEnv(t)
	task := env.newTask(t, "gets an identity")
	env.run(t, task.Id)

	claimed := env.claim(t)
	assert.NotEmpty(t, claimed.McpClientId)
	assert.NotEmpty(t, claimed.McpClientSecret)

	acc := accounts.of(t, claimed.Id)
	assert.Equal(t, claimed.McpClientId, acc.clientID)
	assert.Equal(t, taskKey(t, task.Id), acc.taskID)
	assert.True(t, acc.active)
	assert.True(t, strings.HasPrefix(acc.name, "job #"+claimed.Id[:8]+" · "), acc.name)
}

func TestWithoutJobAccountsAClaimedJobHasNoIdentity(t *testing.T) {
	env := browserJobEnv(t)
	env.run(t, env.newTask(t, "no accounts").Id)
	claimed := env.claim(t)
	assert.Empty(t, claimed.McpClientId)
	assert.Empty(t, claimed.McpClientSecret)
}

func TestAJobsAccountEndsWithTheJob(t *testing.T) {
	env, accounts := accountsEnv(t)

	// Completed.
	done := env.newTask(t, "completes")
	env.run(t, done.Id)
	first := env.claim(t)
	_, err := env.runner.CompleteJob(bearer(env.token),
		&factoryv1.CompleteJobRequest{JobId: first.Id, Succeeded: true})
	require.NoError(t, err)
	assert.False(t, accounts.of(t, first.Id).active)

	// Stopped.
	stopped := env.newTask(t, "stops")
	env.run(t, stopped.Id)
	second := env.claim(t)
	_, err = env.stop(t, stopped.Id)
	require.NoError(t, err)
	assert.False(t, accounts.of(t, second.Id).active)

	// Lost: noticed when the board is read.
	lost := env.newTask(t, "vanishes")
	env.run(t, lost.Id)
	third := env.claim(t)
	_, err = testDB.Exec(context.Background(),
		`UPDATE factory.jobs SET last_check_in = now() - interval '6 minutes'
		 WHERE id = $1`, third.Id)
	require.NoError(t, err)
	_, err = env.tasks.ListTasks(context.Background(), &factoryv1.ListTasksRequest{})
	require.NoError(t, err)
	assert.False(t, accounts.of(t, third.Id).active)

	// Each job had an account of its own.
	assert.NotEqual(t,
		accounts.of(t, first.Id).clientID, accounts.of(t, second.Id).clientID)
}

func TestAnAccountThatWasNotRevokedIsSweptOnTheNextRead(t *testing.T) {
	env, accounts := accountsEnv(t)
	task := env.newTask(t, "leaks")
	env.run(t, task.Id)
	job := env.claim(t)

	// The job ended without its account being revoked (a failed revoke).
	_, err := testDB.Exec(context.Background(),
		`UPDATE factory.jobs SET status = 'failed', finished_at = now()
		 WHERE id = $1`, job.Id)
	require.NoError(t, err)
	require.True(t, accounts.of(t, job.Id).active)

	env.task(t, task.Id) // any read sweeps
	assert.False(t, accounts.of(t, job.Id).active)

	// And one whose job row is gone altogether.
	other := env.newTask(t, "orphan")
	env.run(t, other.Id)
	orphan := env.claim(t)
	_, err = testDB.Exec(context.Background(),
		`DELETE FROM factory.jobs WHERE id = $1`, orphan.Id)
	require.NoError(t, err)
	env.task(t, task.Id)
	assert.False(t, accounts.of(t, orphan.Id).active)
}

type brokenAccounts struct{}

func (brokenAccounts) CreateForJob(
	context.Context, string, string, agentaccounts.Scope,
) (*agentaccounts.Account, string, error) {
	return nil, "", errors.New("accounts are down")
}

func (brokenAccounts) RevokeForJob(context.Context, uuid.UUID) error { return nil }

func (brokenAccounts) ActiveJobs(context.Context) ([]uuid.UUID, error) {
	return nil, nil
}

func (brokenAccounts) ScopeOf(
	context.Context, uuid.UUID,
) (*agentaccounts.Scope, error) {
	return nil, nil //nolint:nilnil // not scoped
}

func (brokenAccounts) UserForJob(
	context.Context, uuid.UUID,
) (uuid.UUID, bool, error) {
	return uuid.Nil, false, nil
}

func (brokenAccounts) OwnerNames(
	context.Context, []uuid.UUID,
) (map[uuid.UUID]string, error) {
	return nil, errors.New("accounts are down")
}

var _ factory.JobAccounts = brokenAccounts{}

func TestAJobThatCannotHaveAnAccountIsFailedNotRun(t *testing.T) {
	env := newJobEnvWith(t, true, "browser", factory.WithJobAccounts(brokenAccounts{}))
	task := env.newTask(t, "no identity")
	env.run(t, task.Id)

	_, err := env.runner.ClaimJob(bearer(env.token), &factoryv1.ClaimJobRequest{})
	require.Error(t, err)

	got := env.task(t, task.Id)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU, got.Task.Status)
	require.Len(t, got.Jobs, 1)
	assert.Equal(t, factoryv1.JobStatus_JOB_STATUS_FAILED, got.Jobs[0].Status)
	require.Len(t, got.Comments, 1)
	assert.Contains(t, got.Comments[0].Body, "Could not create the job's agent account")
}

func TestAJobAccountSeesAndActsOnItsOwnTaskOnly(t *testing.T) {
	env, accounts := accountsEnv(t)
	mine := env.newTask(t, "my task")
	other := env.newTask(t, "someone else's task")
	env.run(t, mine.Id)
	claimed := env.claim(t)
	acc := accounts.of(t, claimed.Id)
	jobUser := &domain.User{
		ID: acc.userID, Email: "job@agent.invalid", Role: domain.RoleAgent,
		AppAccess: []string{"factory"}, WriteAccess: []string{"factory"},
		PrincipalID: "", HasMFA: false, DisplayName: "", Program: false,
	}
	session := mcpSessionOn(t, env.app, jobUser)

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
	assert.Equal(t, "agent:"+acc.userID+" (agent of "+adminID+")", comments[0].Author)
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
	env, _ := accountsEnv(t)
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
	env, accounts := accountsEnv(t)
	mine := env.newTask(t, "mine")
	other := env.newTask(t, "not mine")
	env.run(t, mine.Id)
	claimed := env.claim(t)
	acc := accounts.of(t, claimed.Id)
	_, err := env.runner.CompleteJob(bearer(env.token),
		&factoryv1.CompleteJobRequest{JobId: claimed.Id, Succeeded: true})
	require.NoError(t, err)
	require.False(t, accounts.of(t, claimed.Id).active)

	// A request already past authentication when the job ended is not widened
	// into a person's agent account.
	session := mcpSessionOn(t, env.app, &domain.User{
		ID: acc.userID, Email: "job@agent.invalid", Role: domain.RoleAgent,
		AppAccess: []string{"factory"}, WriteAccess: []string{"factory"},
		PrincipalID: "", HasMFA: false, DisplayName: "", Program: false,
	})
	_, err = callTool(t, session, "factory_get_task", map[string]any{"id": other.Id})
	require.Error(t, err)
	_, err = callTool(t, session, "factory_move_task",
		map[string]any{"id": other.Id, "status": "done"})
	require.Error(t, err)
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_BACKLOG,
		env.task(t, other.Id).Task.Status)
}

func TestARoutineJobGetsAnAccountWithoutATaskScope(t *testing.T) {
	env, accounts := accountsEnv(t)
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
	assert.NotEmpty(t, claimed.McpClientId)
	assert.NotEmpty(t, claimed.McpClientSecret)
	acc := accounts.of(t, claimed.Id)
	assert.Equal(t, uuid.Nil, acc.taskID)

	session := mcpSessionOn(t, env.app, &domain.User{
		ID: acc.userID, Email: "job@agent.invalid", Role: domain.RoleAgent,
		AppAccess: []string{"factory"}, WriteAccess: []string{"factory"},
		PrincipalID: "", HasMFA: false, DisplayName: "", Program: false,
	})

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
	env, accounts := accountsEnv(t)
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
	acc := accounts.of(t, claimed.Id)
	session := mcpSessionOn(t, env.app, &domain.User{
		ID: acc.userID, Email: "job@agent.invalid", Role: domain.RoleAgent,
		AppAccess: []string{"factory"}, WriteAccess: []string{"factory"},
		PrincipalID: "", HasMFA: false, DisplayName: "", Program: false,
	})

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
	assert.Equal(t, "agent:"+acc.userID, by)

	ran, err := callTool(t, session, "factory_run_routine",
		map[string]any{"name": "other", "repo_id": seededRepoID(t)})
	require.NoError(t, err)
	assert.Equal(t, "other", str(t, ran, "job", "routine"))

	_, err = callTool(t, session, "factory_delete_routine",
		map[string]any{"name": "other", "repo_id": seededRepoID(t)})
	require.NoError(t, err)
}

func TestAJobsAccountIsOwnedByThePersonWhoStartedIt(t *testing.T) {
	env, accounts := accountsEnv(t)
	env.run(t, env.newTask(t, "owned").Id)

	claimed := env.claim(t)
	assert.Equal(t, "human:"+adminID, accounts.of(t, claimed.Id).owner)
}

func TestAnAgentsActionsShowTheirOwner(t *testing.T) {
	env, accounts := accountsEnv(t)
	task := env.newTask(t, "attributed")
	env.run(t, task.Id)
	claimed := env.claim(t)
	jobAgent := "agent:" + accounts.of(t, claimed.Id).userID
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
	env, accounts := accountsEnv(t)
	autoPickup(t, true)
	parent := env.newLabelledTask(t, "big feature", "epic:big")
	env.run(t, parent.Id)
	claimed := env.claim(t)
	acc := accounts.of(t, claimed.Id)
	session := mcpSessionOn(t, env.app, &domain.User{
		ID: acc.userID, Email: "job@agent.invalid", Role: domain.RoleAgent,
		AppAccess: []string{"factory"}, WriteAccess: []string{"factory"},
		PrincipalID: "", HasMFA: false, DisplayName: "", Program: false,
	})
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
