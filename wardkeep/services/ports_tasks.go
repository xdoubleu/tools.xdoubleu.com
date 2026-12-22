package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// TaskStore is every task role, for the callers that hand them out: New,
// NotifyReporters and the contract suite. Services take the roles.
type TaskStore interface {
	TaskReader
	TaskEditor
	TaskStages
	TaskPickup
	TaskMerges
	ReporterRecorder
	ReporterClaims
	SetLabels(
		ctx context.Context,
		id uuid.UUID,
		labels []string,
	) error
}

// TaskReader looks tasks and their comments up.
type TaskReader interface {
	ByKeys(
		ctx context.Context,
		ids []uuid.UUID,
		numbers []int64,
	) ([]models.Task, error)
	Comments(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]models.Comment, error)
	Find(
		ctx context.Context,
		f models.TaskFilter,
	) ([]models.Task, error)
	Get(ctx context.Context, id uuid.UUID) (*models.Task, error)
	List(
		ctx context.Context,
		query string,
	) ([]models.Task, error)
	Resolve(ctx context.Context, ref string) (uuid.UUID, error)
}

// TaskEditor files and rewrites tasks and comments on them.
type TaskEditor interface {
	AddComment(
		ctx context.Context,
		taskID uuid.UUID,
		author string,
		body string,
	) (*models.Comment, error)
	Create(
		ctx context.Context,
		t models.Task,
		actor models.Actor,
	) (*models.Task, error)
	Update(
		ctx context.Context,
		t models.Task,
		actor models.Actor,
	) (*models.Task, error)
}

// TaskStages moves a task between columns and sets or ends its wait.
type TaskStages interface {
	Move(
		ctx context.Context,
		id uuid.UUID,
		status models.Status,
	) (*models.Task, error)
	// ClearWait ends a task's wait; a task without one is left alone.
	ClearWait(ctx context.Context, id uuid.UUID) error
	SetWait(
		ctx context.Context,
		id uuid.UUID,
		w models.WaitParams,
		actor models.Actor,
	) error
}

// TaskPickup chooses the next task and ties it to the runner that takes it.
type TaskPickup interface {
	BlockPickup(
		ctx context.Context,
		id uuid.UUID,
		reason string,
	) (*models.Task, error)
	// SetRunner pins the task to the runner that holds its local branch.
	SetRunner(ctx context.Context, id, runnerID uuid.UUID, branch string) error
	// Pin is the runner a task is pinned to and its local branch; uuid.Nil and ""
	// when it is not pinned.
	Pin(ctx context.Context, id uuid.UUID) (uuid.UUID, string, error)
	NextReady(ctx context.Context) (*models.PickupCandidate, error)
	NoteAutoPickupOff(ctx context.Context) error
	Statuses(
		ctx context.Context,
		ids []uuid.UUID,
	) (map[uuid.UUID]models.Status, error)
}

// TaskMerges records and reads what of the tasks has been merged.
type TaskMerges interface {
	MergedBetween(
		ctx context.Context,
		from, to time.Time,
	) ([]models.Task, error)
	SetMergeSHA(
		ctx context.Context,
		id uuid.UUID,
		sha string,
	) error
	AllMerged(ctx context.Context, numbers []int64) (bool, error)
}

// ReporterRecorder records who reported the problem behind a task.
type ReporterRecorder interface {
	// SetReporter records the user whose report filed the task.
	SetReporter(ctx context.Context, id uuid.UUID, userID string) error
}

// ReporterClaims hands out the one notice a reporter gets.
type ReporterClaims interface {
	// ClaimReporterNotice atomically marks the reporter of a Done task as told
	// and returns them; false when there is none or they were already told.
	ClaimReporterNotice(ctx context.Context, id uuid.UUID) (string, bool, error)
}

// ChatTasks is what a chat does with tasks: read the one it is about, and file,
// update and hand off the one it leaves behind.
type ChatTasks interface {
	TaskEditor
	Get(ctx context.Context, id uuid.UUID) (*models.Task, error)
	Comments(
		ctx context.Context,
		taskID uuid.UUID,
	) ([]models.Comment, error)
	Move(
		ctx context.Context,
		id uuid.UUID,
		status models.Status,
	) (*models.Task, error)
	// ClearWait ends a task's wait; a task without one is left alone.
	ClearWait(ctx context.Context, id uuid.UUID) error
	// SetRunner pins the task to the runner that holds its local branch.
	SetRunner(ctx context.Context, id, runnerID uuid.UUID, branch string) error
}

// taskGetter and waitEnder are what ClearOwnerWait needs.
type taskGetter interface {
	Get(ctx context.Context, id uuid.UUID) (*models.Task, error)
}

type waitEnder interface {
	// ClearWait ends a task's wait; a task without one is left alone.
	ClearWait(ctx context.Context, id uuid.UUID) error
}

// taskMover is what moveStage needs.
type taskMover interface {
	Move(
		ctx context.Context,
		id uuid.UUID,
		status models.Status,
	) (*models.Task, error)
	// ClearWait ends a task's wait; a task without one is left alone.
	ClearWait(ctx context.Context, id uuid.UUID) error
}

// taskRoles is the task storage of a JobService, one field per role.
type taskRoles struct {
	read   TaskReader
	edit   TaskEditor
	stages TaskStages
	pickup TaskPickup
	merges TaskMerges
}

func newTaskRoles(s TaskStore) taskRoles {
	return taskRoles{read: s, edit: s, stages: s, pickup: s, merges: s}
}
