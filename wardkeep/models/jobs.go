package models

import (
	"time"

	"github.com/google/uuid"
)

// JobStatus is where a job is in its life.
type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobRunning   JobStatus = "running"
	JobSucceeded JobStatus = "succeeded"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
	// JobLost is a running job that stopped checking in.
	JobLost JobStatus = "lost"
)

// Finished reports whether the job can no longer change.
func (s JobStatus) Finished() bool {
	return s == JobSucceeded || s == JobFailed || s == JobCancelled || s == JobLost
}

// JobKind tells a task's or routine's job from a chat session's.
type JobKind string

const (
	JobKindTask JobKind = "task"
	// JobKindChat is a chat session's job: created running, pinned to a runner.
	JobKindChat JobKind = "chat"
)

const (
	// ConflictAuthor creates the jobs that fix a lingering pull request of a task.
	ConflictAuthor = "system:conflict"
	// LimitRequeueAuthor creates the jobs that continue a task after a usage limit.
	LimitRequeueAuthor = "system:limit-requeue"
	// EnvFaultResetAuthor comments when a human moves a task out of Needs you to
	// Ready: the runner's environment faults before it no longer count.
	EnvFaultResetAuthor = "system:env-fault-reset"
	// TimeoutRetryAuthor creates the one job that retries a task whose job timed out.
	TimeoutRetryAuthor = "system:timeout-retry"
	// RedPRRoutine is the routine that repairs a red or lingering pull request.
	RedPRRoutine = "red-pr-repair"
)

// Job is one run of a harness on a task, on the runner's Mac.
type Job struct {
	ID uuid.UUID
	// Kind is empty on a job to create, which makes it a task job.
	Kind JobKind
	// TaskID is uuid.Nil for a routine's job, which has no task.
	TaskID uuid.UUID
	// Routine names the routine a task-less job runs; empty for a task's job.
	Routine string
	// TaskNumber is the task's human-readable number.
	TaskNumber int64
	RepoID     uuid.UUID
	Harness    Harness
	// Model is the OpenRouter model of an OpenCode job; empty for Claude Code.
	Model     string
	Prompt    string
	Status    JobStatus
	Branch    string
	SessionID string
	Outcome   string
	// ParentJobID is the job a Reply resumes; nil for a job started by Run.
	ParentJobID *uuid.UUID
	// PRURL is the pull request the job opened, if it did.
	PRURL string
	// RunnerID is the runner that claimed the job; nil until it is claimed.
	RunnerID *uuid.UUID
	// PRState, PRCI and PRReview are where the pull request stands, as last read
	// from GitHub; empty until it has been read.
	PRState  string
	PRCI     string
	PRReview string
	// Limited says the harness's provider stopped the job on a usage limit;
	// LimitResetsAt is when it lifts, nil if unsaid.
	Limited       bool
	LimitResetsAt *time.Time
	// FinishedHarness and FinishedModel are what finished the job after it
	// continued on the fallback; empty when the first harness did.
	FinishedHarness Harness
	FinishedModel   string
	CreatedBy       string
	CreatedAt       time.Time
	// AlertKey is rule plus fingerprint of the alert that queued the job, and
	// AlertContext the alert as JSON; both empty for a job no alert queued.
	AlertKey     string
	AlertContext string
	// SlackChannel and SlackThreadTS locate the message a critical alert posted,
	// which the job's progress replies under; empty without one.
	SlackChannel  string
	SlackThreadTS string
	// StartedAt, LastCheckIn and FinishedAt are nil until they happen.
	StartedAt   *time.Time
	LastCheckIn *time.Time
	FinishedAt  *time.Time
}

// IsChat reports whether the job holds a chat session's runner slot.
func (j *Job) IsChat() bool {
	return j.Kind == JobKindChat
}

// IsRoutine reports whether the job belongs to a routine, not a task.
func (j *Job) IsRoutine() bool {
	return j.Routine != ""
}

// Routine is a named job the server starts on a schedule, with no task.
type Routine struct {
	Name    string
	RepoID  uuid.UUID
	Enabled bool
	// IntervalMinutes is the time between scheduled runs; 0 runs it by hand only.
	IntervalMinutes int
	CreatedAt       time.Time
	// UpdatedBy is who last saved it, as "<kind>:<id>".
	UpdatedBy string
	// LastJob is the routine's newest job; nil until it has run.
	LastJob *Job
}

// JobEvent is one line of a job's log.
type JobEvent struct {
	JobID     uuid.UUID
	Seq       int
	Kind      string
	Payload   string
	CreatedAt time.Time
}

// JobLine is one numbered line of harness output, as the runner sends it.
type JobLine struct {
	Seq  int
	Line string
}

// JobTimings is where a job's time went, in seconds, and how many attempts were
// repeated by the stage that failed.
type JobTimings struct {
	Agent, Gates, Publish, CI, Merge, Total float64
	GateRetries, PushRetries, CIRetries     int
}

// FailureCounts are the counts behind the factory failure gauges.
type FailureCounts struct {
	RedPullRequests int
	JobsWithoutPR   int
	// NoPRJobs names jobs counted in JobsWithoutPR as "T-n <job id>".
	NoPRJobs          []string
	UnverifiedOutcome int
	StuckPullRequests int
}

// ChatState is where a chat session stands.
type ChatState string

const (
	// ChatIdle waits for the person's next message.
	ChatIdle ChatState = "idle"
	// ChatWorking is the harness at work on a message.
	ChatWorking ChatState = "working"
	// ChatAsking waits for the person to answer a question the harness asked.
	ChatAsking ChatState = "asking"
	// ChatPaused stopped its VM after sitting idle and freed the runner's slot;
	// the next message starts it again in the same worktree.
	ChatPaused ChatState = "paused"
	// ChatLimited hit its harness's usage limit and offers a switch; a switch or
	// a new message takes it out again.
	ChatLimited ChatState = "limited"
	ChatStopped ChatState = "stopped"
)

// ChatSession is an interactive session between a person and a harness on one
// runner.
type ChatSession struct {
	ID uuid.UUID
	// RepoID is uuid.Nil until a repo is attached to a repo-less chat.
	RepoID uuid.UUID
	// TaskID is uuid.Nil for a session about no task.
	TaskID  uuid.UUID
	Harness Harness
	// RunnerID is the runner the session is pinned to.
	RunnerID uuid.UUID
	// JobID is the chat job that holds the runner's slot.
	JobID uuid.UUID
	State ChatState
	// Branch is the worktree branch the session commits to.
	Branch string
	// Report is what the session left behind when it stopped.
	Report string
	// LastMessage is the person's newest message, cut short for the list.
	LastMessage string
	// NextHarness and LimitResets are the offer of a limited chat: the harness to
	// switch to ("" for none) and when the limit lifts (nil if unknown).
	NextHarness string
	LimitResets *time.Time
	// HandOffTaskID is the task the chat was handed off to, uuid.Nil for none; the
	// runner commits the chat's changes to its branch when it closes.
	HandOffTaskID uuid.UUID
	LastSeq       int
	CreatedBy     string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	StoppedAt     *time.Time
}

// KeepsWorktree says the chat belongs to a task or was handed off to one, so its
// worktree outlives it.
func (c ChatSession) KeepsWorktree() bool {
	return c.TaskID != uuid.Nil || c.HandOffTaskID != uuid.Nil
}

// ChatEvent is one numbered entry of a chat session's transcript.
type ChatEvent struct {
	SessionID uuid.UUID
	Seq       int
	Kind      string
	Payload   string
	CreatedAt time.Time
}

// ChatEventInput is an event to append; the store numbers it.
type ChatEventInput struct {
	Kind    string
	Payload string
}

// The kinds of event the service itself writes; the runner adds its own.
const (
	ChatEventMessage = "user_message"
	ChatEventAnswer  = "user_answer"
	ChatEventStopped = "stopped"
	// ChatEventSwitchRequest asks the runner to move a limited chat to another
	// harness; its payload is JSON {"harness","model"}.
	ChatEventSwitchRequest = "switch_request"
	// The runner's events: ChatEventLimited reports a usage limit, with a JSON
	// payload {"next","resets"}; ChatEventSwitch reports the move is done.
	ChatEventLimited = "limited"
	ChatEventSwitch  = "switch"
	// ChatEventRepoAttached is the board attaching a repo to a repo-less chat; its
	// payload is JSON {"repo_id","owner","name"}.
	ChatEventRepoAttached = "repo_attached"
	// ChatEventHandOff tells the runner the chat is handed off as a task, so it
	// commits what the closed chat left; it comes before the stopped event.
	ChatEventHandOff = "handoff"
	// ChatEventAsk is a question the agent put to the person with chat_ask; its
	// seq is the question's id. ChatEventAskAnswer is the person's reply to it.
	ChatEventAsk       = "ask"
	ChatEventAskAnswer = "ask_answer"
)

// PhaseStat is the spread of one phase's seconds over the jobs that reached it.
type PhaseStat struct {
	Phase  string
	Jobs   int
	Median float64
	P90    float64
}

// JobDay is one UTC day of jobs, by the day they were created.
type JobDay struct {
	Day         time.Time
	Jobs        int
	MedianTotal float64
	// FirstGreen and FirstRed count the jobs whose pull request's first
	// settled CI run passed or failed.
	FirstGreen, FirstRed int
}

// RedFirstRun is a job whose pull request's first settled CI run failed.
type RedFirstRun struct {
	JobID      uuid.UUID
	TaskNumber int
	PRURL      string
	CreatedAt  time.Time
}

// FactoryJobStats is how the factory's jobs performed over a window.
type FactoryJobStats struct {
	Phases []PhaseStat
	Days   []JobDay
	Red    []RedFirstRun
}
