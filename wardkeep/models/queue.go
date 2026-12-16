package models

import (
	"bytes"
	"slices"
	"time"

	"github.com/google/uuid"
)

// TaskJob is the job working on a task, or waiting for a runner, as the board shows it.
type TaskJob struct {
	TaskID uuid.UUID
	// TaskNumber is the task's human-readable number, what the board shows as its id.
	TaskNumber int64
	// Status is JobRunning or JobQueued.
	Status JobStatus
	// Position is 1-based among queued jobs; 0 while running.
	Position int
	// StartedAt and Runner are set while running; Runner is the runner's name.
	StartedAt *time.Time
	Runner    string
}

// priorityQueued reports whether a runner claims the job ahead of the rest: a
// conflict fix, a limit requeue or the red-PR repair routine.
func priorityQueued(j Job) bool {
	return j.CreatedBy == ConflictAuthor || j.CreatedBy == LimitRequeueAuthor ||
		j.Routine == RedPRRoutine
}

func cmpFirst(aFirst, bFirst bool) int {
	switch {
	case aFirst == bFirst:
		return 0
	case aFirst:
		return -1
	}
	return 1
}

// ClaimsBefore is the order a runner claims queued jobs in: priority jobs, then
// those the github webhook queued, then oldest first. It mirrors the ORDER BY of
// the jobs store's Claim, which stays the truth; change both together.
func ClaimsBefore(a, b Job) int {
	if c := cmpFirst(priorityQueued(a), priorityQueued(b)); c != 0 {
		return c
	}
	aHook, bHook := a.CreatedBy == "system:github", b.CreatedBy == "system:github"
	if c := cmpFirst(aHook, bHook); c != 0 {
		return c
	}
	if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
		return c
	}
	return bytes.Compare(a.ID[:], b.ID[:])
}

// TaskJobs maps each task to its running job, else its place in the claim queue.
// Jobs without a task (routines, chats) take a queue place but get no entry.
// runners names runners by id.
func TaskJobs(active []Job, runners map[uuid.UUID]string) map[uuid.UUID]TaskJob {
	var queued []Job
	out := map[uuid.UUID]TaskJob{}
	for _, j := range active {
		switch {
		case j.Status == JobQueued:
			queued = append(queued, j)
		case j.Status == JobRunning && j.TaskID != uuid.Nil:
			tj := TaskJob{
				TaskID: j.TaskID, TaskNumber: j.TaskNumber, Status: JobRunning,
				Position: 0, StartedAt: j.StartedAt, Runner: "",
			}
			if j.RunnerID != nil {
				tj.Runner = runners[*j.RunnerID]
			}
			out[j.TaskID] = tj
		}
	}
	slices.SortFunc(queued, ClaimsBefore)
	for i, j := range queued {
		if j.TaskID == uuid.Nil {
			continue
		}
		// A task running a job keeps its running entry.
		if _, seen := out[j.TaskID]; !seen {
			out[j.TaskID] = TaskJob{
				TaskID: j.TaskID, TaskNumber: j.TaskNumber, Status: JobQueued,
				Position: i + 1, StartedAt: nil, Runner: "",
			}
		}
	}
	return out
}
