package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
)

func TestPushableIsDependabotRenovateTheOwnerAndTheFactoryApp(t *testing.T) {
	for author, want := range map[string]bool{
		"dependabot[bot]":       true,
		"Renovate[bot]":         true,
		"XDoubleU":              true,
		"xdoubleu-factory[bot]": true,
		"stranger":              false,
		"someone-else[bot]":     false,
		"claude":                false,
		"":                      false,
	} {
		assert.Equal(t, want, pushable(author, "xdoubleu"), author)
	}
}

func TestMergeRefusedErrorCarriesGitHubsMessage(t *testing.T) {
	err := &MergeRefusedError{Message: "Base branch was modified."}
	assert.Equal(t, "merge refused: Base branch was modified.", err.Error())
}

func TestRepairTaskNamesThePullRequestBranchAndRequiresABuild(t *testing.T) {
	p := models.LingeringPullRequest{
		URL: "https://github.com/o/r/pull/3721", Branch: "fix/t1004-runner-jobs-off",
		HeadSHA: "abc", Reason: models.LingerConflicting, RepoID: uuid.Nil,
		Number: 3721, Lingering: true, Author: "xdoubleu",
	}
	body := newLingeringTask(models.Repo{
		ID: uuid.Nil, Owner: "", Name: "", DefaultBranch: "", TimeLimitMinutes: 0,
		AutoPickup: false, RequireReview: false, SentryProjects: nil, RedPRLabel: "",
		RedPRBranchPrefix: "", AlertSecretHash: "", ArchivedAt: nil,
		CreatedAt: time.Time{}, UpdatedAt: time.Time{},
	}, p, "k").Body
	for _, text := range []string{
		body, conflictPrompt(p.URL, "main", "abc"), ciPrompt(p.URL, "abc"),
	} {
		assert.Contains(t, text, "own head branch")
		assert.Contains(t, text, "Commit on the current job branch")
		assert.Contains(t, text, "go build ./...")
	}
	assert.Contains(t, body, "`fix/t1004-runner-jobs-off`")
}

func TestLingeringTaskURLReadsTheKeyAtTheEndOfTheBody(t *testing.T) {
	url, ok := lingeringTaskURL("Fix it.\n\n(lingering:https://github.com/o/r/pull/9@abc)")
	assert.True(t, ok)
	assert.Equal(t, "https://github.com/o/r/pull/9", url)

	for _, body := range []string{"no key", "(lingering:no-close", "(lingering:@abc)"} {
		_, ok = lingeringTaskURL(body)
		assert.False(t, ok, body)
	}
}

func TestAPullRequestSettlesOnceClosedOrNoLongerLingering(t *testing.T) {
	const url = "https://github.com/o/r/pull/9"
	open := map[string]bool{url: true}
	row := func(lingering bool) []models.LingeringPullRequest {
		return []models.LingeringPullRequest{{
			URL: url, RepoID: uuid.Nil, Number: 9, Branch: "b", HeadSHA: "abc",
			Lingering: lingering, Reason: "", Author: "",
		}}
	}
	assert.True(t, lingeringSettled(url, map[string]bool{}, row(true)), "closed or merged")
	assert.True(t, lingeringSettled(url, open, row(false)), "fixed")
	assert.False(t, lingeringSettled(url, open, row(true)), "still lingering")
	assert.False(t, lingeringSettled(url, open, nil), "open but unarmed")
}

// lingeringTasks is a TaskStore holding the tasks closeSettledLingering reads;
// Find leaves bodies out, as the real stores do.
type lingeringTasks struct {
	TaskStore

	tasks   map[uuid.UUID]*models.Task
	moved   map[uuid.UUID]models.Status
	getErr  error
	findErr error
}

func (s *lingeringTasks) Find(
	context.Context, models.TaskFilter,
) ([]models.Task, error) {
	out := make([]models.Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		bodyless := *t
		bodyless.Body = ""
		out = append(out, bodyless)
	}
	return out, s.findErr
}

func (s *lingeringTasks) ByKeys(
	_ context.Context, ids []uuid.UUID, _ []int64,
) ([]models.Task, error) {
	var out []models.Task
	for _, id := range ids {
		out = append(out, *s.tasks[id])
	}
	return out, s.getErr
}

func (s *lingeringTasks) Get(_ context.Context, id uuid.UUID) (*models.Task, error) {
	return s.tasks[id], s.getErr
}

func (s *lingeringTasks) AddComment(
	context.Context, uuid.UUID, string, string,
) (*models.Comment, error) {
	return nil, nil //nolint:nilnil // the comment isn't read
}

func (s *lingeringTasks) Move(
	_ context.Context, id uuid.UUID, to models.Status,
) (*models.Task, error) {
	s.moved[id] = to
	return s.tasks[id], nil
}

func TestCloseSettledLingeringClosesOnlyTasksWhosePullRequestSettled(t *testing.T) {
	const live, closed = "https://github.com/o/r/pull/1", "https://github.com/o/r/pull/2"
	task := func(status models.Status, url string) *models.Task {
		task := testTask(uuid.New(), "t", "Fix it.\n\n(lingering:"+url+"@abc)")
		task.Status = status
		return task
	}
	settled := task(models.StatusNeedsYou, closed)
	lingering := task(models.StatusNeedsYou, live)
	working := task(models.StatusInProgress, closed)
	done := task(models.StatusDone, closed)
	keyless := testTask(uuid.New(), "t", "no key")
	store := &lingeringTasks{TaskStore: nil, moved: map[uuid.UUID]models.Status{},
		getErr: nil, findErr: nil, tasks: map[uuid.UUID]*models.Task{}}
	for _, t := range []*models.Task{settled, lingering, working, done, keyless} {
		store.tasks[t.ID] = t
	}
	//nolint:exhaustruct // only tasks matters
	svc := &JobService{tasks: newTaskRoles(store)}
	ps := []models.LingeringPullRequest{{
		URL: live, RepoID: uuid.Nil, Number: 1, Branch: "b", HeadSHA: "abc",
		Lingering: true, Reason: models.LingerCIFailed, Author: "",
	}}

	giveUps, err := svc.openGiveUps(t.Context())
	require.NoError(t, err)
	require.NoError(t, svc.closeSettledLingering(
		t.Context(), giveUps[uuid.Nil], map[string]bool{live: true}, ps))
	assert.Equal(t,
		map[uuid.UUID]models.Status{settled.ID: models.StatusDone}, store.moved)

	store.getErr = errors.New("gone")
	_, err = svc.openGiveUps(t.Context())
	require.Error(t, err)
	store.findErr = errors.New("down")
	_, err = svc.openGiveUps(t.Context())
	require.Error(t, err)
}

func TestAGreenCiPassHeldBackByAnotherFailingCheckLingersAndIsFixed(t *testing.T) {
	status := PullRequestStatus{
		State: StateOpen, CI: "failing", Review: "", Mergeable: mergeBlocked,
		MergeSHA: "", HeadSHA: "abc", Armed: true, RequiredCI: "passing",
	}
	var repo models.Repo
	row := lingeringRow(openPull{
		repo: repo,
		pull: OpenPullRequest{
			URL: "u", Title: "", Body: "", Number: 9, Branch: "b", Author: "a",
			SameRepo: true, Labels: nil,
		},
		refs: nil,
	}, status)
	assert.True(t, row.Lingering)
	assert.Equal(t, models.LingerCIFailed, row.Reason)

	fix := lingeringFix(linkedReview{
		task: nil, url: "u", repo: repo, branch: "b", status: status,
	})
	assert.Equal(t, ciSignature("abc"), fix.sig)
	assert.Contains(t, fix.prompt, "cannot merge")
	assert.Contains(t, fix.what, "failing check")

	status.Armed = false
	assert.Empty(t, lingeringFix(linkedReview{
		task: nil, url: "u", repo: repo, branch: "b", status: status,
	}).sig, "an unarmed pull request waits on its author")
}

type gateLingering struct {
	LingeringPullRequestStore
	ps []models.LingeringPullRequest
}

func (g gateLingering) Gating(context.Context) ([]models.LingeringPullRequest, error) {
	return g.ps, nil
}

type gateLinked struct {
	LinkedPullRequestStore
	tasks map[string][]uuid.UUID
}

func (g gateLinked) TasksForURLs(
	context.Context,
	[]string,
) (map[string][]uuid.UUID, error) {
	return g.tasks, nil
}

type gateJobs struct {
	JobStore
	byTask []models.Job
}

func (g gateJobs) ByTask(context.Context, uuid.UUID) ([]models.Job, error) {
	return g.byTask, nil
}

//nolint:exhaustruct // the test fills what the gate reads
func TestTheLingeringGateNamesTheJobHandlingATasksPullRequest(t *testing.T) {
	task := uuid.New()
	p := models.LingeringPullRequest{
		URL: "u", Number: 7, Branch: "agent/t1-x", Reason: models.LingerConflicting,
	}
	handler := func(jobs ...models.Job) string {
		s := &JobService{
			lingering: gateLingering{ps: []models.LingeringPullRequest{p}},
			linked:    gateLinked{tasks: map[string][]uuid.UUID{"u": {task}}},
			jobs:      newJobRoles(gateJobs{byTask: jobs}),
		}
		gate, err := s.LingeringGate(context.Background())
		require.NoError(t, err)
		require.Len(t, gate, 1)
		assert.Equal(t, models.LingeringGate{
			URL: "u", Number: 7, Reason: models.LingerConflicting, Handler: gate[0].Handler,
		}, gate[0])
		return gate[0].Handler
	}
	assert.Equal(t, models.HandlerNone, handler())
	assert.Equal(t, models.HandlerNone, handler(models.Job{Status: models.JobSucceeded}))
	assert.Equal(t, models.HandlerTaskJob, handler(models.Job{Status: models.JobRunning}))
	assert.Equal(t, models.HandlerFixJob, handler(
		models.Job{Status: models.JobQueued, CreatedBy: conflictAuthor}))
}

//nolint:exhaustruct // the test fills what the gate reads
func TestTheLingeringGateUsesATasksJobForALinkedPullRequestOnAnyBranch(t *testing.T) {
	task := uuid.New()
	p := models.LingeringPullRequest{
		URL: "u", Number: 7, Branch: "fix/manual-branch", Reason: models.LingerConflicting,
	}
	s := &JobService{
		lingering: gateLingering{ps: []models.LingeringPullRequest{p}},
		linked:    gateLinked{tasks: map[string][]uuid.UUID{"u": {task}}},
		jobs:      newJobRoles(gateJobs{byTask: []models.Job{{Status: models.JobRunning}}}),
	}
	gate, err := s.LingeringGate(context.Background())
	require.NoError(t, err)
	require.Len(t, gate, 1)
	assert.Equal(t, models.HandlerTaskJob, gate[0].Handler)
}

type nudgeJobs struct {
	JobStore
	byTask []models.Job
	nudged map[uuid.UUID]string
}

func (n *nudgeJobs) ByTask(context.Context, uuid.UUID) ([]models.Job, error) {
	return n.byTask, nil
}

func (n *nudgeJobs) SetNudge(
	_ context.Context, id uuid.UUID, nudge, _ string,
) (bool, error) {
	n.nudged[id] = nudge
	return true, nil
}

//nolint:exhaustruct // the test fills what the resolver reads
func TestALingeringFixIsNudgedOntoTheRunningJobOnItsBranch(t *testing.T) {
	task := &models.Task{ID: uuid.New(), Status: models.StatusInReview}
	review := linkedReview{
		task: task, url: "u", branch: "agent/t1-x",
		repo:   models.Repo{DefaultBranch: "main"},
		status: PullRequestStatus{HeadSHA: "abc", Mergeable: mergeConflicting},
	}
	running := models.Job{ID: uuid.New(), Status: models.JobRunning, Branch: "agent/t1-x"}
	run := func(jobs ...models.Job) map[uuid.UUID]string {
		jobStore := &nudgeJobs{byTask: jobs, nudged: map[uuid.UUID]string{}}
		s := &JobService{
			jobs: newJobRoles(jobStore),
			tasks: newTaskRoles(&lingeringTasks{
				tasks: map[uuid.UUID]*models.Task{task.ID: task},
			}),
		}
		require.NoError(t, s.resolveLingering(context.Background(), review))
		return jobStore.nudged
	}
	nudged := run(running)
	assert.Contains(t, nudged[running.ID], conflictSignature("abc"))
	assert.Empty(t, run(models.Job{
		ID: uuid.New(), Status: models.JobQueued, Branch: "agent/t1-x",
	}), "a queued job has nothing to nudge")
	assert.Empty(t, run(models.Job{
		ID: uuid.New(), Status: models.JobRunning, Branch: "other",
	}), "another branch's job is left alone")
}
