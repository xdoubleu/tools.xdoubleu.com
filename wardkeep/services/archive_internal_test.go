package services

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/storage"
)

// archiveRepos is a RepoStore holding one repo.
type archiveRepos struct {
	RepoStore
	repo     models.Repo
	archived int
}

func (r *archiveRepos) Get(context.Context, uuid.UUID) (*models.Repo, error) {
	repo := r.repo
	return &repo, nil
}

func (r *archiveRepos) Archive(context.Context, uuid.UUID) (*models.Repo, error) {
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

func (s *archiveTasks) Get(context.Context, uuid.UUID) (*models.Task, error) {
	//nolint:exhaustruct // test
	return &models.Task{RepoID: s.repoID, Title: "t", Body: "b"}, nil
}

func (s *archiveTasks) Create(
	_ context.Context, t models.Task, _ models.Actor,
) (*models.Task, error) {
	s.created++
	return &t, nil
}

func (s *archiveTasks) Update(
	_ context.Context, t models.Task, _ models.Actor,
) (*models.Task, error) {
	return &t, nil
}

func (s *archiveTasks) Move(
	context.Context, uuid.UUID, models.Status,
) (*models.Task, error) {
	return &models.Task{}, nil //nolint:exhaustruct // test
}

func (s *archiveTasks) List(context.Context, string) ([]models.Task, error) {
	return nil, nil
}

func (s *archiveTasks) NoteAutoPickupOff(context.Context) error { return nil }

func (s *archiveTasks) NextReady(context.Context) (*models.PickupCandidate, error) {
	if !s.next {
		return nil, storage.ErrNotFound
	}
	return &models.PickupCandidate{TaskID: uuid.New()}, nil //nolint:exhaustruct // test
}

type archiveRoutines struct {
	RoutineStore
	saved int
}

func (r *archiveRoutines) Save(
	_ context.Context, routine models.Routine,
) (*models.Routine, error) {
	r.saved++
	return &routine, nil
}

func boardActor() models.Actor {
	return models.Actor{
		Kind: models.ActorHuman, ID: "u", Browser: true, Admin: true, Via: "",
	}
}

func scriptActor() models.Actor {
	return models.Actor{
		Kind: models.ActorAgent, ID: "a", Browser: false, Admin: false, Via: "",
	}
}

func archivedRepo() *archiveRepos {
	at := time.Now()
	return &archiveRepos{ //nolint:exhaustruct // test
		repo: models.Repo{ArchivedAt: &at}, //nolint:exhaustruct // test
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
		Title: "t", Body: "b", Priority: models.PriorityP2,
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
			svc := &TaskService{
				read: tasks, edit: tasks, stages: tasks, repos: tc.repos,
			}
			id := uuid.New()
			_, createErr := svc.Create(t.Context(), boardActor(), uuid.New(), in)
			_, updateErr := svc.Update(t.Context(), boardActor(), id, in)
			_, moveErr := svc.Move(t.Context(), boardActor(), id, models.StatusBacklog)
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
	svc := &JobService{
		tasks: newTaskRoles(tasks), repos: archivedRepo(), routines: routines,
	}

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

	routine := &models.Routine{ //nolint:exhaustruct // test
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
		Title: "t", Body: "b", Priority: models.PriorityP2,
	}
	_, err := svc.Tasks.Update(t.Context(), boardActor(), uuid.New(), in)
	require.ErrorContains(t, err, "removed from the board")
}

type archiveJobs struct {
	JobStore
	job models.Job
}

func (j *archiveJobs) Get(context.Context, uuid.UUID) (*models.Job, error) {
	job := j.job
	return &job, nil
}

func TestReportedBugsAreFiledForTheJobsRepo(t *testing.T) {
	runner := uuid.New()
	tasks := &archiveTasks{repoID: uuid.New()} //nolint:exhaustruct // test
	//nolint:exhaustruct // only what ReportBlocked reads
	svc := &JobService{
		jobs: newJobRoles(
			&archiveJobs{job: models.Job{RunnerID: &runner}}), //nolint:exhaustruct // test
		tasks: newTaskRoles(tasks),
		repos: &archiveRepos{}, //nolint:exhaustruct // test
	}
	require.NoError(t, svc.ReportBlocked(
		t.Context(), runner, uuid.New(), "no image change fixes the network", nil,
	))
	assert.Equal(t, 1, tasks.created)
}

func (s *archiveTasks) ClearWait(context.Context, uuid.UUID) error { return nil }
