package local

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	factoryv1 "tools.xdoubleu.com/wardkeep/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/storage"
)

// actorLabeler names the owner of agent actors.
type actorLabeler interface {
	ActorLabels(ctx context.Context, actors []string) map[string]string
}

// presenter converts board data to the DTOs the SPA reads.
type presenter struct {
	labels actorLabeler
}

// mapError turns a service error into a Connect error.
func mapError(err error) error {
	var connectErr *connect.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &connectErr):
		return connectErr
	}
	code := connect.CodeInternal
	switch {
	case errors.Is(err, services.ErrInvalid):
		code = connect.CodeInvalidArgument
	case errors.Is(err, services.ErrForbidden):
		code = connect.CodePermissionDenied
	case errors.Is(err, services.ErrConflict), errors.Is(err, storage.ErrConflict):
		code = connect.CodeAlreadyExists
	case errors.Is(err, services.ErrRateLimited):
		code = connect.CodeResourceExhausted
	case errors.Is(err, storage.ErrNotFound):
		code = connect.CodeNotFound
	}
	return connect.NewError(code, err.Error()).WithCause(err)
}

func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, connect.NewError(connect.CodeInvalidArgument, "invalid id")
	}
	return parsed, nil
}

func statusToProto(s models.Status) factoryv1.TaskStatus {
	switch s {
	case models.StatusBacklog:
		return factoryv1.TaskStatus_TASK_STATUS_BACKLOG
	case models.StatusWaiting:
		return factoryv1.TaskStatus_TASK_STATUS_WAITING
	case models.StatusReady:
		return factoryv1.TaskStatus_TASK_STATUS_READY
	case models.StatusInProgress:
		return factoryv1.TaskStatus_TASK_STATUS_IN_PROGRESS
	case models.StatusInReview:
		return factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW
	case models.StatusNeedsYou:
		return factoryv1.TaskStatus_TASK_STATUS_NEEDS_YOU
	case models.StatusDone:
		return factoryv1.TaskStatus_TASK_STATUS_DONE
	case models.StatusTesting:
		return factoryv1.TaskStatus_TASK_STATUS_TESTING
	}
	return factoryv1.TaskStatus_TASK_STATUS_UNSPECIFIED
}

// statusFromProto maps an unknown or unspecified status to "", which the
// service rejects.
func statusFromProto(s factoryv1.TaskStatus) models.Status {
	for _, status := range []models.Status{
		models.StatusBacklog, models.StatusWaiting, models.StatusReady,
		models.StatusInProgress, models.StatusInReview, models.StatusNeedsYou,
		models.StatusDone, models.StatusTesting,
	} {
		if statusToProto(status) == s {
			return status
		}
	}
	return ""
}

func priorityToProto(p models.Priority) factoryv1.TaskPriority {
	switch p {
	case models.PriorityP0:
		return factoryv1.TaskPriority_TASK_PRIORITY_P0
	case models.PriorityP1:
		return factoryv1.TaskPriority_TASK_PRIORITY_P1
	case models.PriorityP2:
		return factoryv1.TaskPriority_TASK_PRIORITY_P2
	case models.PriorityInvalid:
	}
	return factoryv1.TaskPriority_TASK_PRIORITY_UNSPECIFIED
}

// priorityFromProto maps unspecified to "", which the service defaults on
// create, and an unknown value to one the service rejects.
func priorityFromProto(p factoryv1.TaskPriority) models.Priority {
	if p == factoryv1.TaskPriority_TASK_PRIORITY_UNSPECIFIED {
		return ""
	}
	for _, priority := range []models.Priority{
		models.PriorityP0, models.PriorityP1, models.PriorityP2,
	} {
		if priorityToProto(priority) == p {
			return priority
		}
	}
	return models.PriorityInvalid
}

func waitKindToProto(k models.WaitKind) factoryv1.WaitKind {
	switch k {
	case models.WaitTasks:
		return factoryv1.WaitKind_WAIT_KIND_TASKS
	case models.WaitDeploy:
		return factoryv1.WaitKind_WAIT_KIND_DEPLOY
	case models.WaitOwner:
		return factoryv1.WaitKind_WAIT_KIND_OWNER
	case models.WaitPullRequest:
		return factoryv1.WaitKind_WAIT_KIND_PULL_REQUEST
	}
	return factoryv1.WaitKind_WAIT_KIND_UNSPECIFIED
}

// waitFromProto maps the wait of a move request; nil when it has none.
func waitFromProto(w *factoryv1.WaitParams) *services.WaitInput {
	if w == nil {
		return nil
	}
	kind := models.WaitKind("")
	for _, k := range []models.WaitKind{
		models.WaitTasks, models.WaitDeploy, models.WaitOwner, models.WaitPullRequest,
	} {
		if waitKindToProto(k) == w.Kind {
			kind = k
		}
	}
	return &services.WaitInput{
		Kind: kind, TaskRefs: w.TaskIds, Text: w.Text, ReviewAt: w.ReviewAt,
	}
}

// labelled is the actor with its owner when it is an agent, else as it is.
func labelled(labels map[string]string, actor string) string {
	if label, ok := labels[actor]; ok {
		return label
	}
	return actor
}

func (p presenter) tasks(ctx context.Context, tasks []models.Task) []*factoryv1.Task {
	actors := make([]string, len(tasks))
	for i := range tasks {
		actors[i] = tasks[i].CreatedBy
	}
	labels := p.labels.ActorLabels(ctx, actors)
	out := make([]*factoryv1.Task, len(tasks))
	for i := range tasks {
		out[i] = protoTask(&tasks[i], labels)
	}
	return out
}

func (p presenter) task(ctx context.Context, t *models.Task) *factoryv1.Task {
	return protoTask(t, p.labels.ActorLabels(ctx, []string{t.CreatedBy}))
}

func (p presenter) comments(
	ctx context.Context,
	comments []models.Comment,
) []*factoryv1.Comment {
	actors := make([]string, len(comments))
	for i := range comments {
		actors[i] = comments[i].Author
	}
	labels := p.labels.ActorLabels(ctx, actors)
	out := make([]*factoryv1.Comment, len(comments))
	for i := range comments {
		out[i] = protoComment(&comments[i], labels)
	}
	return out
}

func (p presenter) comment(ctx context.Context, c *models.Comment) *factoryv1.Comment {
	return protoComment(c, p.labels.ActorLabels(ctx, []string{c.Author}))
}

func (p presenter) detail(
	ctx context.Context,
	d *services.TaskDetail,
) *factoryv1.GetTaskResponse {
	pulls := make([]*factoryv1.PullRequest, len(d.Pulls))
	for i := range d.Pulls {
		pulls[i] = &factoryv1.PullRequest{
			Url: d.Pulls[i].URL, State: d.Pulls[i].State, Ci: d.Pulls[i].CI,
			Review: d.Pulls[i].Review, Mergeable: d.Pulls[i].Mergeable,
		}
	}
	jobs := make([]*factoryv1.Job, len(d.Jobs))
	for i := range d.Jobs {
		jobs[i] = protoJob(&d.Jobs[i])
	}
	return &factoryv1.GetTaskResponse{
		Task: p.task(ctx, d.Task), Comments: p.comments(ctx, d.Comments),
		Jobs: jobs, PullRequests: pulls,
	}
}

func protoTask(t *models.Task, labels map[string]string) *factoryv1.Task {
	return &factoryv1.Task{
		Id:                models.TaskRef(t.Number),
		RepoId:            t.RepoID.String(),
		Title:             t.Title,
		Body:              t.Body,
		Status:            statusToProto(t.Status),
		Priority:          priorityToProto(t.Priority),
		Labels:            t.Labels,
		CreatedBy:         labelled(labels, t.CreatedBy),
		CreatedAt:         t.CreatedAt.Format(time.RFC3339),
		UpdatedAt:         t.UpdatedAt.Format(time.RFC3339),
		CommentCount:      int32(t.CommentCount), //nolint:gosec // a count
		PrUrl:             t.PRURL,
		PrState:           t.PRState,
		PrCi:              t.PRCI,
		PrReview:          t.PRReview,
		PrMergeable:       t.PRMergeable,
		PickupApproved:    t.PickupApproved,
		PickupBlockReason: t.PickupBlocked,
		DeployState:       string(t.Deploy),
		DeployReason:      t.DeployReason,
		Wait:              protoWait(t.Wait),
		Signals:           protoSignals(t.Signals),
	}
}

func protoSignals(sigs []models.TaskSignal) []*factoryv1.TaskSignal {
	out := make([]*factoryv1.TaskSignal, len(sigs))
	for i, s := range sigs {
		closedAt := ""
		if s.ClosedAt != nil {
			closedAt = s.ClosedAt.UTC().Format(time.RFC3339)
		}
		out[i] = &factoryv1.TaskSignal{
			Source: s.Source, ExternalId: s.ExternalID, Url: s.URL,
			State: s.State, ClosedAt: closedAt, ClosedReason: s.ClosedReason,
		}
	}
	return out
}

func protoWait(w *models.TaskWait) *factoryv1.TaskWait {
	if w == nil {
		return nil
	}
	ids := make([]string, len(w.TaskNumbers))
	for i, n := range w.TaskNumbers {
		ids[i] = models.TaskRef(n)
	}
	out := &factoryv1.TaskWait{
		Kind: waitKindToProto(w.Kind), Text: w.Text, TaskIds: ids, SetBy: w.SetBy,
		SetAt: w.SetAt.Format(time.RFC3339),
	}
	if w.ReviewAt != nil {
		out.ReviewAt = w.ReviewAt.Format(time.RFC3339)
	}
	return out
}

func protoComment(c *models.Comment, labels map[string]string) *factoryv1.Comment {
	return &factoryv1.Comment{
		Id:        c.ID.String(),
		Author:    labelled(labels, c.Author),
		Body:      c.Body,
		CreatedAt: c.CreatedAt.Format(time.RFC3339),
	}
}

func jobStatusToProto(s models.JobStatus) factoryv1.JobStatus {
	switch s {
	case models.JobQueued:
		return factoryv1.JobStatus_JOB_STATUS_QUEUED
	case models.JobRunning:
		return factoryv1.JobStatus_JOB_STATUS_RUNNING
	case models.JobSucceeded:
		return factoryv1.JobStatus_JOB_STATUS_SUCCEEDED
	case models.JobFailed:
		return factoryv1.JobStatus_JOB_STATUS_FAILED
	case models.JobCancelled:
		return factoryv1.JobStatus_JOB_STATUS_CANCELLED
	case models.JobLost:
		return factoryv1.JobStatus_JOB_STATUS_LOST
	}
	return factoryv1.JobStatus_JOB_STATUS_UNSPECIFIED
}

// protoJob is a job as the task's detail lists it.
func protoJob(j *models.Job) *factoryv1.Job {
	taskID := ""
	if !j.IsRoutine() {
		taskID = models.TaskRef(j.TaskNumber)
	}
	return &factoryv1.Job{
		Id:        j.ID.String(),
		TaskId:    taskID,
		Routine:   j.Routine,
		Status:    jobStatusToProto(j.Status),
		Branch:    j.Branch,
		CreatedAt: j.CreatedAt.Format(time.RFC3339),
		PrUrl:     j.PRURL,
		PrState:   j.PRState,
		PrCi:      j.PRCI,
		PrReview:  j.PRReview,
		Model:     j.Model,
		Outcome:   j.Outcome,
	}
}

func protoRepo(r *models.Repo) *factoryv1.Repo {
	return &factoryv1.Repo{
		Id:                r.ID.String(),
		Owner:             r.Owner,
		Name:              r.Name,
		DefaultBranch:     r.DefaultBranch,
		AutoPickup:        r.AutoPickup,
		RequireReview:     r.RequireReview,
		SentryProject:     r.SentryProject,
		RedPrLabel:        r.RedPRLabel,
		RedPrBranchPrefix: r.RedPRBranchPrefix,
		//nolint:gosec // bounded to 1..1440 by the service and the column
		TimeLimitMinutes: int32(r.TimeLimitMinutes),
	}
}

func repoInput(r *factoryv1.Repo) services.RepoInput {
	return services.RepoInput{
		Owner:             r.GetOwner(),
		Name:              r.GetName(),
		DefaultBranch:     r.GetDefaultBranch(),
		AutoPickup:        r.GetAutoPickup(),
		RequireReview:     r.GetRequireReview(),
		SentryProject:     r.GetSentryProject(),
		RedPRLabel:        r.GetRedPrLabel(),
		RedPRBranchPrefix: r.GetRedPrBranchPrefix(),
		TimeLimitMinutes:  int(r.GetTimeLimitMinutes()),
	}
}
