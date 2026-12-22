package models_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

// job builds a task job in status; the rest of its fields stay zero.
func job(
	status models.JobStatus,
	createdBy, routine string,
	createdAt time.Time,
) models.Job {
	var j models.Job
	j.ID, j.TaskID, j.Status = uuid.New(), uuid.New(), status
	j.CreatedBy, j.Routine, j.CreatedAt = createdBy, routine, createdAt
	return j
}

func TestClaimOrder(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	mk := func(createdBy, routine string, age time.Duration) models.Job {
		return job(models.JobQueued, createdBy, routine, t0.Add(age))
	}
	plain := mk("user:a", "", 0)
	newer := mk("user:a", "", time.Minute)
	webhook := mk("system:github", "", 2*time.Minute)
	conflict := mk(models.ConflictAuthor, "", 3*time.Minute)
	requeue := mk(models.LimitRequeueAuthor, "", 4*time.Minute)
	repair := mk("system:routine", models.RedPRRoutine, 5*time.Minute)

	jobs := []models.Job{newer, webhook, plain, repair, requeue, conflict}
	got := models.TaskJobs(jobs, nil)

	want := []models.Job{conflict, requeue, repair, webhook, plain, newer}
	for i, j := range want {
		assert.Equal(t, models.JobQueued, got[j.TaskID].Status)
		assert.Equal(t, i+1, got[j.TaskID].Position, "job %d", i)
	}
}

func TestClaimOrderTiesBreakOnID(t *testing.T) {
	at := time.Now()
	a := job(models.JobQueued, "", "", at)
	b := job(models.JobQueued, "", "", at)
	a.ID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	b.ID = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	assert.Negative(t, models.ClaimsBefore(a, b))
	assert.Positive(t, models.ClaimsBefore(b, a))
	assert.Zero(t, models.ClaimsBefore(a, a))
}

func TestTaskJobsRunningAndTasklessJobs(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	runnerID := uuid.New()
	running := job(models.JobRunning, "", "", t0)
	running.RunnerID, running.StartedAt = &runnerID, &t0
	running.TaskNumber = 7
	routine := job(models.JobQueued, "", "x", t0)
	routine.TaskID = uuid.Nil
	queued := job(models.JobQueued, "", "", t0.Add(time.Minute))

	got := models.TaskJobs(
		[]models.Job{queued, routine, running}, map[uuid.UUID]string{runnerID: "mac"},
	)

	assert.Len(t, got, 2, "a task-less job gets no entry")
	assert.Equal(t, models.TaskJob{
		TaskID: running.TaskID, TaskNumber: 7, Status: models.JobRunning,
		Position: 0, StartedAt: &t0, Runner: "mac",
	}, got[running.TaskID])
	assert.Equal(t, 2, got[queued.TaskID].Position, "a routine's queued job takes a place")
}
