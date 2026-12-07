package runner

import (
	"context"
	"errors"
	"time"
)

// claimTimeout stays above the server's 20 s hold on ClaimJob.
const claimTimeout = 35 * time.Second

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

func timingsOf(p *PhaseTimes, total time.Duration) *timingsJSON {
	if p == nil {
		return nil
	}
	return &timingsJSON{
		AgentSeconds: p.Agent.Seconds(), GatesSeconds: p.Gates.Seconds(),
		PublishSeconds: p.Publish.Seconds(),
		CISeconds:      p.CI.Seconds(), MergeSeconds: p.Merge.Seconds(),
		TotalSeconds: total.Seconds(), GateRetries: p.Retries[causeGate],
		PushRetries: p.Retries["push"], CIRetries: p.Retries["ci"],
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
		Timings: timingsOf(end.Times, end.Total),
	}
	if !end.ResetsAt.IsZero() {
		req.LimitResetsAt = end.ResetsAt.UTC().Format(time.RFC3339)
	}
	return c.call(ctx, "CompleteJob", token, pairTimeout, req, &struct{}{})
}
