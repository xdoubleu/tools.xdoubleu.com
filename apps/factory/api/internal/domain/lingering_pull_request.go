package domain

import "github.com/google/uuid"

// Why an armed pull request lingers.
const (
	LingerConflicting = "conflicting"
	LingerCIFailed    = "ci_failed"
)

// LingeringPullRequest is an open same-repo pull request with auto-merge armed,
// as the poller last read it. It lingers when it is stuck: it conflicts with the
// base, or the required check failed at its current head. Pending CI is not
// stuck. The head at which a fix job already failed is kept beside it in storage.
type LingeringPullRequest struct {
	URL       string
	RepoID    uuid.UUID
	Number    int
	Branch    string
	HeadSHA   string
	Lingering bool
	Reason    string
	// Author is the login that opened it; read each poll, never stored.
	Author string
}

// What is handling a lingering pull request that holds auto pickup.
const (
	// HandlerFixJob is a fix job, queued or running: a conflict or repair job on the
	// task's branch, or red-pr-repair.
	HandlerFixJob = "fix_job"
	// HandlerTaskJob is the task's own job, still running.
	HandlerTaskJob = "task_job"
	// HandlerRoutineOff is a pull request red-pr-repair would fix, with the routine
	// off or aimed at another repo.
	HandlerRoutineOff = "routine_off"
	// HandlerNone is nothing yet: the next poll queues a job, or the author is one
	// the host may not push for.
	HandlerNone = "none"
)

// LingeringGate is a lingering pull request that holds auto pickup and what is
// handling it.
type LingeringGate struct {
	URL     string
	Number  int
	Reason  string
	Handler string
}
