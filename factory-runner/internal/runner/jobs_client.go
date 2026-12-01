package runner

import (
	"context"
	"errors"
	"time"
)

// claimTimeout stays above the server's 20 s hold on ClaimJob.
const claimTimeout = 35 * time.Second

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
	// RequireReview is set when the repo wants a human review: the pull request is
	// opened without auto-merge.
	RequireReview bool `json:"requireReview"`
	// LocalBranch says Branch may exist only in a handed-off chat's clone on this
	// Mac, which the job continues from when the branch is not on GitHub.
	LocalBranch bool `json:"localBranch"`
}

// JobAPI is the server side of running jobs.
type JobAPI interface {
	// ClaimJob waits for the oldest queued job; nil means none came in the hold.
	// maxJobs is how many jobs this runner may have running at once; harness and
	// model are what this Mac runs them on, recorded on the claimed job.
	ClaimJob(
		ctx context.Context, token string, maxJobs int, harness, model string,
	) (*ClaimedJob, error)
	// CheckIn reports a running job alive and says whether to stop it.
	CheckIn(ctx context.Context, token, jobID, sessionID string) (bool, error)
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

type claimJobResponse struct {
	Job *ClaimedJob `json:"job"`
}

type checkInRequest struct {
	JobID     string `json:"jobId"`
	SessionID string `json:"sessionId"`
}

type checkInResponse struct {
	Stop bool `json:"stop"`
}

type appendJobEventsRequest struct {
	JobID string      `json:"jobId"`
	Lines []EventLine `json:"lines"`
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
	Times *phaseTimes
	Total time.Duration
}

type completeJobRequest struct {
	JobID         string   `json:"jobId"`
	Succeeded     bool     `json:"succeeded"`
	Outcome       string   `json:"outcome"`
	SessionID     string   `json:"sessionId"`
	PRURL         string   `json:"prUrl"`
	Limited       bool     `json:"limited,omitempty"`
	LimitResetsAt string   `json:"limitResetsAt,omitempty"`
	Blocked       string   `json:"blocked,omitempty"`
	WaitingOn     []string `json:"waitingOn,omitempty"`

	FinishedHarness string `json:"finishedHarness,omitempty"`
	FinishedModel   string `json:"finishedModel,omitempty"`

	Timings *timingsJSON `json:"timings,omitempty"`
}

// timingsJSON is a job's phase times and retries, in seconds and counts.
type timingsJSON struct {
	AgentSeconds   float64 `json:"agentSeconds"`
	GatesSeconds   float64 `json:"gatesSeconds"`
	PublishSeconds float64 `json:"publishSeconds"`
	CISeconds      float64 `json:"ciSeconds"`
	MergeSeconds   float64 `json:"mergeSeconds"`
	TotalSeconds   float64 `json:"totalSeconds"`
	GateRetries    int     `json:"gateRetries,omitempty"`
	PushRetries    int     `json:"pushRetries,omitempty"`
	CIRetries      int     `json:"ciRetries,omitempty"`
}

func (p *phaseTimes) json(total time.Duration) *timingsJSON {
	if p == nil {
		return nil
	}
	return &timingsJSON{
		AgentSeconds: p.agent.Seconds(), GatesSeconds: p.gates.Seconds(),
		PublishSeconds: p.publish.Seconds(),
		CISeconds:      p.ci.Seconds(), MergeSeconds: p.merge.Seconds(),
		TotalSeconds: total.Seconds(), GateRetries: p.retries["gate"],
		PushRetries: p.retries["push"], CIRetries: p.retries["ci"],
	}
}

type finishedTasksRequest struct {
	TaskIDs []string `json:"taskIds"`
}

type finishedTasksResponse struct {
	TaskIDs []string `json:"taskIds"`
}

type pushTokenRequest struct {
	JobID string `json:"jobId"`
}

type pushTokenResponse struct {
	Token string `json:"token"`
}

// PushUnavailable reports that the server can't give a push token for good: no
// GitHub App is set up, or it isn't installed on the repo. The work then stays
// on the Mac.
func PushUnavailable(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "failed_precondition"
}

// GetPushToken implements JobAPI.
func (c *Client) GetPushToken(
	ctx context.Context,
	token, jobID string,
) (string, error) {
	var resp pushTokenResponse
	err := c.call(ctx, "GetPushToken", token, pairTimeout,
		pushTokenRequest{JobID: jobID}, &resp)
	return resp.Token, err
}

// ListFinishedTasks implements JobAPI.
func (c *Client) ListFinishedTasks(
	ctx context.Context,
	token string,
	taskIDs []string,
) ([]string, error) {
	var resp finishedTasksResponse
	err := c.call(ctx, "ListFinishedTasks", token, pairTimeout,
		finishedTasksRequest{TaskIDs: taskIDs}, &resp)
	return resp.TaskIDs, err
}

type claimJobRequest struct {
	MaxJobs int    `json:"maxJobs"`
	Harness string `json:"harness"`
	Model   string `json:"model"`
}

// ClaimJob implements JobAPI.
func (c *Client) ClaimJob(
	ctx context.Context,
	token string,
	maxJobs int,
	harness, model string,
) (*ClaimedJob, error) {
	var resp claimJobResponse
	err := c.call(ctx, "ClaimJob", token, claimTimeout,
		claimJobRequest{MaxJobs: maxJobs, Harness: harness, Model: model}, &resp)
	if err != nil {
		return nil, err
	}
	return resp.Job, nil
}

// CheckIn implements JobAPI.
func (c *Client) CheckIn(
	ctx context.Context,
	token, jobID, sessionID string,
) (bool, error) {
	var resp checkInResponse
	err := c.call(ctx, "CheckIn", token, pairTimeout,
		checkInRequest{JobID: jobID, SessionID: sessionID}, &resp)
	return resp.Stop, err
}

// AppendJobEvents implements JobAPI.
func (c *Client) AppendJobEvents(
	ctx context.Context,
	token, jobID string,
	lines []EventLine,
) error {
	return c.call(ctx, "AppendJobEvents", token, pairTimeout,
		appendJobEventsRequest{JobID: jobID, Lines: lines}, &struct{}{})
}

type addJobCommentRequest struct {
	JobID string `json:"jobId"`
	Body  string `json:"body"`
}

// AddJobComment implements JobAPI.
func (c *Client) AddJobComment(
	ctx context.Context,
	token, jobID, body string,
) error {
	return c.call(ctx, "AddJobComment", token, pairTimeout,
		addJobCommentRequest{JobID: jobID, Body: body}, &struct{}{})
}

// CompleteJob implements JobAPI.
func (c *Client) CompleteJob(
	ctx context.Context,
	token, jobID string,
	end JobEnd,
) error {
	req := completeJobRequest{
		JobID: jobID, Succeeded: end.Succeeded, Outcome: end.Outcome,
		SessionID: end.SessionID, PRURL: end.PRURL, Limited: end.Limited,
		LimitResetsAt: "", Blocked: end.Blocked, WaitingOn: end.WaitingOn,
		FinishedHarness: end.FinishedHarness, FinishedModel: end.FinishedModel,
		Timings: end.Times.json(end.Total),
	}
	if !end.ResetsAt.IsZero() {
		req.LimitResetsAt = end.ResetsAt.UTC().Format(time.RFC3339)
	}
	return c.call(ctx, "CompleteJob", token, pairTimeout, req, &struct{}{})
}

// hasBoard says the claim carries the job's own board account.
func (j *ClaimedJob) hasBoard() bool {
	return j.MCPClientID != "" && j.MCPClientSecret != ""
}
