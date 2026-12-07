package local

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardcase/vm"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/runner"
	"tools.xdoubleu.com/wardkeep/services"
)

// DefaultClaimHold is how long ClaimJob waits for a queued job, as the hosted
// server's hold does.
const DefaultClaimHold = 20 * time.Second

// JobAPI is runner.JobAPI served in-process over the board's job services. The
// token is the paired runner's device token, checked as the hosted server does.
// A runner here reports no repo allowlist, so every repo added on the local board
// is one it may work on: adding it is the approval (ADR-0041/0043 local trust).
type JobAPI struct {
	svc  *services.Services
	hold time.Duration
	push PushCredentials
}

var _ runner.JobAPI = (*JobAPI)(nil)

// NewJobAPI serves jobs from svc; a hold of zero or less is DefaultClaimHold.
func NewJobAPI(svc *services.Services, hold time.Duration) *JobAPI {
	if hold <= 0 {
		hold = DefaultClaimHold
	}
	return &JobAPI{svc: svc, hold: hold, push: nil}
}

// WithPush gives the API the credentials GetPushToken answers from; without them
// no job can push.
func (a *JobAPI) WithPush(p PushCredentials) *JobAPI {
	a.push = p
	return a
}

func (a *JobAPI) runnerOf(ctx context.Context, token string) (uuid.UUID, error) {
	r, err := a.svc.Runners.Authenticate(ctx, token)
	if err != nil {
		return uuid.Nil, err
	}
	return r.ID, nil
}

// harnessOf is the board's harness for the runner's name, which is the wire enum
// name (vm.HarnessClaudeCode) or the board's own.
func harnessOf(name string) models.Harness {
	switch name {
	case vm.HarnessClaudeCode:
		return models.HarnessClaudeCode
	case vm.HarnessOpenCode:
		return models.HarnessOpenCode
	default:
		return models.Harness(name)
	}
}

// ClaimJob implements runner.JobAPI.
func (a *JobAPI) ClaimJob(
	ctx context.Context,
	token string,
	maxJobs int,
	harness, model string,
) (*runner.ClaimedJob, error) {
	id, err := a.runnerOf(ctx, token)
	if err != nil {
		return nil, err
	}
	claimed, err := a.svc.Jobs.ClaimJob(
		ctx, id, maxJobs, harnessOf(harness), model, a.hold)
	if err != nil || claimed == nil {
		return nil, err
	}
	return claimedJob(claimed), nil
}

func claimedJob(c *services.ClaimedJob) *runner.ClaimedJob {
	out := &runner.ClaimedJob{
		TaskID: "", ChatID: "",
		ID: c.Job.ID.String(), RepoID: c.Repo.ID.String(),
		RepoOwner: c.Repo.Owner, RepoName: c.Repo.Name,
		DefaultBranch: c.Repo.DefaultBranch, Prompt: c.Job.Prompt,
		Branch: c.Job.Branch, TimeLimitMinutes: c.Repo.TimeLimitMinutes,
		MCPClientID: c.MCPClientID, MCPClientSecret: c.MCPClientSecret,
		ResumeSessionID: c.ResumeSessionID, Routine: c.Job.Routine,
		RequireReview: c.Repo.RequireReview, LocalBranch: c.LocalBranch,
	}
	if c.ChatID != uuid.Nil {
		out.ChatID = c.ChatID.String()
	}
	if !c.Job.IsRoutine() && !c.Job.IsChat() {
		out.TaskID = models.TaskRef(c.Job.TaskNumber)
	}
	return out
}

// CheckIn implements runner.JobAPI.
func (a *JobAPI) CheckIn(
	ctx context.Context,
	token, jobID, sessionID string,
) (bool, error) {
	if _, err := a.runnerOf(ctx, token); err != nil {
		return false, err
	}
	id, err := uuid.Parse(jobID)
	if err != nil {
		return false, err
	}
	return a.svc.Jobs.CheckIn(ctx, id, sessionID)
}

// AppendJobEvents implements runner.JobAPI.
func (a *JobAPI) AppendJobEvents(
	ctx context.Context,
	token, jobID string,
	lines []runner.EventLine,
) error {
	if _, err := a.runnerOf(ctx, token); err != nil {
		return err
	}
	id, err := uuid.Parse(jobID)
	if err != nil {
		return err
	}
	in := make([]models.JobLine, len(lines))
	for i, l := range lines {
		in[i] = models.JobLine{Seq: l.Seq, Line: l.Line}
	}
	return a.svc.Jobs.AppendEvents(ctx, id, in)
}

// GetPushToken implements runner.JobAPI.
func (a *JobAPI) GetPushToken(
	ctx context.Context,
	token, jobID string,
) (string, error) {
	runnerID, err := a.runnerOf(ctx, token)
	if err != nil {
		return "", err
	}
	if a.push == nil {
		return "", ErrNoPush
	}
	id, err := uuid.Parse(jobID)
	if err != nil {
		return "", err
	}
	repo, err := a.svc.Jobs.RunningRepo(ctx, runnerID, id)
	if err != nil {
		return "", err
	}
	return a.push.Token(ctx, repo.Owner, repo.Name)
}

// ListFinishedTasks implements runner.JobAPI.
func (a *JobAPI) ListFinishedTasks(
	ctx context.Context,
	token string,
	taskIDs []string,
) ([]string, error) {
	if _, err := a.runnerOf(ctx, token); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(taskIDs))
	asked := make(map[uuid.UUID]string, len(taskIDs))
	for _, ref := range taskIDs {
		id, err := a.svc.Tasks.Resolve(ctx, ref)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
		asked[id] = ref
	}
	done, err := a.svc.Jobs.FinishedTasks(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(done))
	for i, id := range done {
		out[i] = asked[id]
	}
	return out, nil
}

// AddJobComment implements runner.JobAPI.
func (a *JobAPI) AddJobComment(ctx context.Context, token, jobID, body string) error {
	rid, err := a.runnerOf(ctx, token)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(jobID)
	if err != nil {
		return err
	}
	return a.svc.Jobs.AddProgressNote(ctx, rid, id, body)
}

// CompleteJob implements runner.JobAPI. The outcome, which carries wardcase's
// leftover report, is commented on the job's task by Jobs.Complete.
func (a *JobAPI) CompleteJob(
	ctx context.Context,
	token, jobID string,
	end runner.JobEnd,
) error {
	rid, err := a.runnerOf(ctx, token)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(jobID)
	if err != nil {
		return err
	}
	var resetsAt *time.Time
	if !end.ResetsAt.IsZero() {
		resetsAt = &end.ResetsAt
	}
	if _, err = a.svc.Jobs.Complete(
		ctx, rid, id, end.Succeeded, end.Outcome, end.SessionID, end.PRURL,
		end.Limited, resetsAt,
	); err != nil {
		return err
	}
	// The job is already over, so a report that fails must not fail the call.
	_ = a.svc.Jobs.ReportBlocked(ctx, rid, id, end.Blocked, end.WaitingOn)
	if end.FinishedHarness != "" {
		_ = a.svc.Jobs.RecordFinishedBy(
			ctx, rid, id, harnessOf(end.FinishedHarness), end.FinishedModel)
	}
	if t := end.Times; t != nil {
		_ = a.svc.Jobs.RecordTimings(ctx, rid, id, models.JobTimings{
			Agent: t.Agent.Seconds(), Gates: t.Gates.Seconds(),
			Publish: t.Publish.Seconds(), CI: t.CI.Seconds(), Merge: t.Merge.Seconds(),
			Total:       end.Total.Seconds(),
			GateRetries: t.Retries["gate"], PushRetries: t.Retries["push"],
			CIRetries: t.Retries["ci"],
		}, end.Succeeded && !end.Limited)
	}
	return nil
}
