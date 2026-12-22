package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

// ChatStore is every chat role, for the callers that hand them out: New and the
// contract suite. Services take the roles.
type ChatStore interface {
	ChatReader
	ChatLog
	ChatLifecycle
	ChatJobs
}

// ChatReader looks chat sessions up.
type ChatReader interface {
	Get(ctx context.Context, id uuid.UUID) (*models.ChatSession, error)
	List(
		ctx context.Context,
		activeOnly bool,
		limit int,
	) ([]models.ChatSession, error)
	// ForJob returns the session of a chat job.
	ForJob(ctx context.Context, jobID uuid.UUID) (*models.ChatSession, error)
	// StoppedAmong returns the stopped sessions among ids pinned to the runner.
	StoppedAmong(
		ctx context.Context,
		runnerID uuid.UUID,
		ids []uuid.UUID,
	) ([]models.ChatSession, error)
}

// ChatLog reads and writes what was said in a session.
type ChatLog interface {
	// Append numbers and adds events to an unstopped session; a stopped one is a
	// conflict.
	Append(
		ctx context.Context,
		id uuid.UUID,
		events []models.ChatEventInput,
	) error
	After(
		ctx context.Context,
		id uuid.UUID,
		afterSeq, limit int,
	) ([]models.ChatEvent, error)
	// Ask appends a question event and moves the session to asking in one step,
	// returning the event's seq; a stopped session is a conflict.
	Ask(ctx context.Context, id uuid.UUID, payload string) (int, error)
	// AppendReport adds text to a session's report, which a person's stop may have
	// set already.
	AppendReport(ctx context.Context, id uuid.UUID, text string) error
}

// ChatLifecycle moves a session through its states.
type ChatLifecycle interface {
	// Start pins the session to its runner and creates its running chat job; a
	// runner already at its job cap is a conflict.
	Start(
		ctx context.Context,
		c models.ChatSession,
		createdBy string,
	) (*models.ChatSession, error)
	// AttachRepo sets the repo of an open session that has none and appends event;
	// a stopped session or one with a repo is a conflict.
	AttachRepo(
		ctx context.Context,
		id, repoID uuid.UUID,
		event models.ChatEventInput,
	) (*models.ChatSession, error)
	// HandOff records the task the session is handed off to and appends the handoff
	// event; a stopped or paused session is a conflict.
	HandOff(ctx context.Context, id, taskID uuid.UUID) (*models.ChatSession, error)
	// Transition moves the session from one of the states to another; a session
	// in none of them is a conflict.
	Transition(
		ctx context.Context,
		id uuid.UUID,
		from []models.ChatState,
		to models.ChatState,
	) (*models.ChatSession, error)
	// Limit moves a going session to limited, with when the limit lifts; a stopped or
	// paused one is a conflict.
	Limit(
		ctx context.Context,
		id uuid.UUID,
		resets *time.Time,
	) (*models.ChatSession, error)
	// Stop ends an unstopped session, keeping its report and finishing its job
	// as jobStatus; a stopped one is a conflict.
	Stop(
		ctx context.Context,
		id uuid.UUID,
		report string,
		jobStatus models.JobStatus,
	) (*models.ChatSession, error)
	// Pause finishes an idle session's chat job, freeing the runner's slot, and
	// moves it to paused; a session in another state is a conflict.
	Pause(ctx context.Context, id uuid.UUID) (*models.ChatSession, error)
	// Reopen starts a new chat job for a paused session and unclaims it, so its
	// runner starts the VM again; a runner at its job cap or a session that is not
	// paused is a conflict.
	Reopen(
		ctx context.Context,
		id uuid.UUID,
		createdBy string,
	) (*models.ChatSession, error)
}

// ChatPurger drops the events of long closed sessions.
type ChatPurger interface {
	// PurgeClosed deletes the events of sessions closed before the cutoff, keeping
	// the session rows, and returns how many sessions it purged.
	PurgeClosed(ctx context.Context, before time.Time) (int, error)
}

// ChatJobs is what running jobs does to chat sessions: a runner claims one, a
// lost job stops one, and old ones are purged.
type ChatJobs interface {
	// ClaimFor marks the oldest unclaimed, unstopped session pinned to the runner
	// as claimed and returns it; none is not found.
	ClaimFor(ctx context.Context, runnerID uuid.UUID) (*models.ChatSession, error)
	// StopForJob stops the unstopped session of a chat job that ended without it;
	// none is not found.
	StopForJob(
		ctx context.Context,
		jobID uuid.UUID,
		report string,
	) (*models.ChatSession, error)
	ChatPurger
}

// chatRoles is the chat storage of a ChatService, one field per role.
type chatRoles struct {
	read  ChatReader
	log   ChatLog
	life  ChatLifecycle
	purge ChatPurger
}

func newChatRoles(s ChatStore) chatRoles {
	return chatRoles{read: s, log: s, life: s, purge: s}
}
