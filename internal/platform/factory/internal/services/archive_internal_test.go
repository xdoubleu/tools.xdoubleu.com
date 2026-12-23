package services

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

// archiveRepos is a RepoStore holding one repo.
type archiveRepos struct {
	RepoStore
	repo     domain.Repo
	archived int
}

func (r *archiveRepos) Get(context.Context, uuid.UUID) (*domain.Repo, error) {
	repo := r.repo
	return &repo, nil
}

func (r *archiveRepos) Archive(context.Context, uuid.UUID) (*domain.Repo, error) {
	r.archived++
	return &r.repo, nil
}

// archiveTasks is a TaskStore holding one task of repoID.
type archiveTasks struct {
	TaskStore
	repoID  uuid.UUID
	created int
	next    bool
}

func (s *archiveTasks) Get(context.Context, uuid.UUID) (*domain.Task, error) {
	//nolint:exhaustruct // test
	return &domain.Task{RepoID: s.repoID, Title: "t", Body: "b"}, nil
}

func (s *archiveTasks) Create(
	_ context.Context, t domain.Task, _ domain.Actor,
) (*domain.Task, error) {
	s.created++
	return &t, nil
}

func (s *archiveTasks) Update(
	_ context.Context, t domain.Task, _ domain.Actor,
) (*domain.Task, error) {
	return &t, nil
}

func (s *archiveTasks) Move(
	context.Context, uuid.UUID, domain.Status,
) (*domain.Task, error) {
	return &domain.Task{}, nil //nolint:exhaustruct // test
}

func (s *archiveTasks) List(context.Context, string) ([]domain.Task, error) {
	return nil, nil
}

func (s *archiveTasks) NoteAutoPickupOff(context.Context) error { return nil }

func (s *archiveTasks) NextReady(context.Context) (*domain.PickupCandidate, error) {
	if !s.next {
		return nil, database.ErrResourceNotFound
	}
	return &domain.PickupCandidate{TaskID: uuid.New()}, nil //nolint:exhaustruct // test
}

type archiveRoutines struct {
	RoutineStore
	saved int
}

func (r *archiveRoutines) Save(
	_ context.Context, routine domain.Routine,
) (*domain.Routine, error) {
	r.saved++
	return &routine, nil
}

func boardActor() domain.Actor {
	return domain.Actor{
		Kind: domain.ActorHuman, ID: "u", Browser: true, Admin: true, Via: "",
	}
}

func scriptActor() domain.Actor {
	return domain.Actor{
		Kind: domain.ActorAgent, ID: "a", Browser: false, Admin: false, Via: "",
	}
}

func archivedRepo() *archiveRepos {
	at := time.Now()
	return &archiveRepos{ //nolint:exhaustruct // test
		repo: domain.Repo{ArchivedAt: &at}, //nolint:exhaustruct // test
	}
}

func TestArchiveIsForTheBoardPage(t *testing.T) {
	repos := &archiveRepos{} //nolint:exhaustruct // test
	svc := NewRepoService(repos)

	_, err := svc.Archive(t.Context(), scriptActor(), uuid.New())
	require.Error(t, err)
	assert.Zero(t, repos.archived)

	_, err = svc.Archive(t.Context(), boardActor(), uuid.New())
	require.NoError(t, err)
	assert.Equal(t, 1, repos.archived)
}

func TestArchivedRepoTasksAreReadOnly(t *testing.T) {
	in := TaskInput{ //nolint:exhaustruct // test
		Title: "t", Body: "b", Priority: domain.PriorityP2,
	}
	for name, tc := range map[string]struct {
		repos     *archiveRepos
		wantError bool
	}{
		"archived": {archivedRepo(), true},
		"active":   {&archiveRepos{}, false}, //nolint:exhaustruct // test
	} {
		t.Run(name, func(t *testing.T) {
			tasks := &archiveTasks{repoID: uuid.New()} //nolint:exhaustruct // test
			svc := &TaskService{repo: tasks, repos: tc.repos}
			id := uuid.New()
			_, createErr := svc.Create(t.Context(), boardActor(), uuid.New(), in)
			_, updateErr := svc.Update(t.Context(), boardActor(), id, in)
			_, moveErr := svc.Move(t.Context(), boardActor(), id, domain.StatusBacklog)
			for _, err := range []error{createErr, updateErr, moveErr} {
				if tc.wantError {
					require.ErrorContains(t, err, "removed from the board")
				} else {
					require.NoError(t, err)
				}
			}
		})
	}
}

func TestArchivedRepoTakesNoJobs(t *testing.T) {
	tasks := &archiveTasks{repoID: uuid.New(), next: true} //nolint:exhaustruct // test
	routines := &archiveRoutines{}                         //nolint:exhaustruct // test
	//nolint:exhaustruct // only the stores these paths read
	svc := &JobService{tasks: tasks, repos: archivedRepo(), routines: routines}

	_, err := svc.Run(t.Context(), boardActor(), uuid.New())
	require.ErrorContains(t, err, "removed from the board")

	// A nil job store would panic if pickup queued anything.
	require.NoError(t, svc.pickUp(t.Context()))

	_, err = svc.SaveRoutine(t.Context(), boardActor(), RoutineInput{
		Name: "sweep", RepoID: uuid.New(), Enabled: true, IntervalMinutes: 30,
	})
	require.ErrorContains(t, err, "removed from the board")
	assert.Zero(t, routines.saved)

	// Disabling a routine of an archived repo stays possible.
	_, err = svc.SaveRoutine(t.Context(), boardActor(), RoutineInput{
		Name: "sweep", RepoID: uuid.New(), Enabled: false, IntervalMinutes: 30,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, routines.saved)

	routine := &domain.Routine{ //nolint:exhaustruct // test
		Name: "sweep", RepoID: uuid.New(),
	}
	_, err = svc.createRoutineJob(t.Context(), routine, "u", "", "")
	require.ErrorContains(t, err, "removed from the board")
}

func TestNewWiresTheArchivedGuard(t *testing.T) {
	svc := New(Stores{ //nolint:exhaustruct // only what Tasks.Update reads
		Tasks: &archiveTasks{repoID: uuid.New()}, //nolint:exhaustruct // test
		Repos: archivedRepo(),
	}, nil, nil, nil, "", "")
	in := TaskInput{ //nolint:exhaustruct // test
		Title: "t", Body: "b", Priority: domain.PriorityP2,
	}
	_, err := svc.Tasks.Update(t.Context(), boardActor(), uuid.New(), in)
	require.ErrorContains(t, err, "removed from the board")
}

type archiveJobs struct {
	JobStore
	job domain.Job
}

func (j *archiveJobs) Get(context.Context, uuid.UUID) (*domain.Job, error) {
	job := j.job
	return &job, nil
}

func TestReportedBugsAreFiledForTheJobsRepo(t *testing.T) {
	runner := uuid.New()
	tasks := &archiveTasks{repoID: uuid.New()} //nolint:exhaustruct // test
	//nolint:exhaustruct // only what ReportBlocked reads
	svc := &JobService{
		jobs:  &archiveJobs{job: domain.Job{RunnerID: &runner}}, //nolint:exhaustruct // test
		tasks: tasks,
		repos: &archiveRepos{}, //nolint:exhaustruct // test
	}
	require.NoError(t, svc.ReportBlocked(
		t.Context(), runner, uuid.New(), "no image change fixes the network", nil,
	))
	assert.Equal(t, 1, tasks.created)
}

func (s *archiveTasks) ClearWait(context.Context, uuid.UUID) error { return nil }
