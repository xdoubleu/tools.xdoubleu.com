package jobloop

import (
	"context"
	"fmt"
	"time"
)

// ClaimedJob is a job as the server hands it over. Every field is untrusted: the
// runner validates it before it touches the disk or starts anything.
type ClaimedJob struct {
	ID               string `json:"id"`
	TaskID           string `json:"taskId"`
	RepoID           string `json:"repoId"`
	RepoOwner        string `json:"repoOwner"`
	RepoName         string `json:"repoName"`
	DefaultBranch    string `json:"defaultBranch"`
	Prompt           string `json:"prompt"`
	Branch           string `json:"branch"`
	TimeLimitMinutes int    `json:"timeLimitMinutes"`
	// MCPClientID and MCPClientSecret are the job's own agent account for the board
	// (empty if the server made none). The secret is a credential like any other.
	MCPClientID     string `json:"mcpClientId"`
	MCPClientSecret string `json:"mcpClientSecret"`
	// ResumeSessionID is set for a Reply's job: the harness session to continue
	// on the task's existing branch.
	ResumeSessionID string `json:"resumeSessionId"`
	// Routine names the routine of a task-less job; TaskID is then empty.
	Routine string `json:"routine"`
	// ChatID is set for a chat session's job: the runner bridges the session to a
	// harness instead of running a prompt. TaskID and Prompt are then empty.
	ChatID string `json:"chatId"`
	// Review is what the server's policy asks of the job's pull request.
	Review *ReviewDecision `json:"review"`
	// LocalBranch says Branch may exist only in a handed-off chat's clone on this
	// Mac, which the job continues from when the branch is not on GitHub.
	LocalBranch bool `json:"localBranch"`
}

// ReviewDecision is what a job's pull request needs before it merges.
type ReviewDecision struct {
	// HumanReview leaves auto-merge off.
	HumanReview bool `json:"humanReview"`
	// Reviewer is the login asked to review; empty asks nobody.
	Reviewer string `json:"reviewer"`
}

// reviewDecision is the server's decision. A claim without one is held for a
// person, so it never merges unreviewed.
func (j *ClaimedJob) reviewDecision() ReviewDecision {
	if j.Review == nil {
		return ReviewDecision{HumanReview: true, Reviewer: ""}
	}
	return *j.Review
}

// HasBoard says the claim carries the job's own board account.
func (j *ClaimedJob) HasBoard() bool {
	return j.MCPClientID != "" && j.MCPClientSecret != ""
}

// JobAPI is the server side of running jobs.
type JobAPI interface {
	// ClaimJob waits for the oldest queued job; nil means none came in the hold.
	// maxJobs is how many jobs this runner may have running at once; harness and
	// model are what this Mac runs them on, recorded on the claimed job.
	ClaimJob(
		ctx context.Context, token string, maxJobs int, harness, model string,
	) (*ClaimedJob, error)
	// CheckIn reports a running job alive and says whether to stop it, with the
	// nudge the server queued for it ("" when none).
	CheckIn(
		ctx context.Context, token, jobID, sessionID string,
	) (stop bool, nudge string, err error)
	// AppendJobEvents sends a batch of the harness's output lines, already redacted.
	AppendJobEvents(ctx context.Context, token, jobID string, lines []EventLine) error
	// GetPushToken returns a short-lived GitHub token for the job's repo.
	GetPushToken(ctx context.Context, token, jobID string) (string, error)
	// ListFinishedTasks returns those of the given task ids that are Done or gone,
	// whose session state can be deleted.
	ListFinishedTasks(
		ctx context.Context,
		token string,
		taskIDs []string,
	) ([]string, error)
	// AddJobComment adds a progress note to the job's task.
	AddJobComment(ctx context.Context, token, jobID, body string) error
	CompleteJob(ctx context.Context, token, jobID string, end JobEnd) error
}

// EventLine is one line of harness output with the number the server keeps it
// under; a retried batch repeats the numbers, so nothing is stored twice.
type EventLine struct {
	Seq  int    `json:"seq"`
	Line string `json:"line"`
}

// JobEnd is how a job ended.
type JobEnd struct {
	Succeeded bool
	Outcome   string
	SessionID string
	// PRURL is the pull request opened for the job's branch, if one was.
	PRURL string
	// Limited says the harness stopped on its provider's usage limit; ResetsAt is
	// when it lifts, zero if the harness did not say.
	Limited  bool
	ResetsAt time.Time
	// Blocked is what stopped the job doing or checking its work in the sandbox;
	// the server files it as a factory-sandbox task. Empty when nothing did.
	Blocked string
	// WaitingOn is the tasks (T-n) the job's task depends on; the server moves it to
	// Waiting on them and files nothing.
	WaitingOn []string
	// FinishedHarness and FinishedModel name what finished the job after it
	// continued on the fallback; empty when the first harness did.
	FinishedHarness string
	FinishedModel   string
	// Times and Total are where the job's time went; nil when it never ran.
	Times *PhaseTimes
	Total time.Duration
}

// PhaseTimes adds up where a job's time goes across its attempts.
type PhaseTimes struct {
	Agent, Gates, Publish, CI, Merge time.Duration
	// Retries counts the attempts that had to be repeated, by cause: gate, push
	// or ci.
	Retries map[string]int
}

func (p *PhaseTimes) Retry(cause string) {
	if p.Retries == nil {
		p.Retries = map[string]int{}
	}
	p.Retries[cause]++
}

// AddWatch splits one watch into the wait for CI and the wait for the merge
// after it; greenAt is zero when CI never passed.
func (p *PhaseTimes) AddWatch(began, greenAt, ended time.Time) {
	if greenAt.IsZero() {
		p.CI += ended.Sub(began)
		return
	}
	p.CI += greenAt.Sub(began)
	p.Merge += ended.Sub(greenAt)
}

func (p *PhaseTimes) Summary(total time.Duration) string {
	round := func(d time.Duration) time.Duration { return d.Round(time.Second) }
	return fmt.Sprintf(
		"Phase times: agent %s, gates %s, push/PR %s, CI %s, merge wait %s (total %s)",
		round(p.Agent), round(p.Gates), round(p.Publish), round(p.CI),
		round(p.Merge), round(total))
}
