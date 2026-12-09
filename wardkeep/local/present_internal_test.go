//nolint:exhaustruct // fixtures set only the fields a case needs
package local

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	factoryv1 "tools.xdoubleu.com/wardkeep/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/storage"
)

type noLabels struct{}

func (noLabels) ActorLabels(context.Context, []string) map[string]string {
	return map[string]string{"agent:1": "agent:1 (owner)"}
}

func TestStatusesRoundTrip(t *testing.T) {
	for _, s := range []models.Status{
		models.StatusBacklog, models.StatusWaiting, models.StatusReady,
		models.StatusInProgress, models.StatusInReview, models.StatusNeedsYou,
		models.StatusDone, models.StatusTesting,
	} {
		assert.Equal(t, s, statusFromProto(statusToProto(s)))
	}
	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_UNSPECIFIED, statusToProto("nope"))
	assert.Equal(t, models.Status(""), statusFromProto(factoryv1.TaskStatus(99)))
}

func TestPrioritiesRoundTrip(t *testing.T) {
	for _, p := range []models.Priority{
		models.PriorityP0, models.PriorityP1, models.PriorityP2,
	} {
		assert.Equal(t, p, priorityFromProto(priorityToProto(p)))
	}
	assert.Equal(t, models.Priority(""),
		priorityFromProto(factoryv1.TaskPriority_TASK_PRIORITY_UNSPECIFIED))
	assert.Equal(t, models.PriorityInvalid, priorityFromProto(factoryv1.TaskPriority(99)))
	assert.Equal(t, factoryv1.TaskPriority_TASK_PRIORITY_UNSPECIFIED,
		priorityToProto(models.PriorityInvalid))
}

func TestWaitFromProto(t *testing.T) {
	assert.Nil(t, waitFromProto(nil))
	for _, k := range []models.WaitKind{
		models.WaitTasks, models.WaitDeploy, models.WaitOwner, models.WaitPullRequest,
	} {
		in := waitFromProto(&factoryv1.WaitParams{
			Kind: waitKindToProto(k), TaskIds: []string{"T-1"}, Text: "why", ReviewAt: "r",
		})
		assert.Equal(t, &services.WaitInput{
			Kind: k, TaskRefs: []string{"T-1"}, Text: "why", ReviewAt: "r",
		}, in)
	}
	unknown := waitFromProto(&factoryv1.WaitParams{Kind: 99})
	assert.Equal(t, models.WaitKind(""), unknown.Kind)
	assert.Equal(t, factoryv1.WaitKind_WAIT_KIND_UNSPECIFIED, waitKindToProto("nope"))
}

func TestMapError(t *testing.T) {
	assert.NoError(t, mapError(nil))
	for err, code := range map[error]connect.Code{
		services.ErrInvalid:     connect.CodeInvalidArgument,
		services.ErrForbidden:   connect.CodePermissionDenied,
		services.ErrConflict:    connect.CodeAlreadyExists,
		storage.ErrConflict:     connect.CodeAlreadyExists,
		services.ErrRateLimited: connect.CodeResourceExhausted,
		storage.ErrNotFound:     connect.CodeNotFound,
		errors.New("boom"):      connect.CodeInternal,
	} {
		assert.Equal(t, code, connect.CodeOf(mapError(fmt.Errorf("wrapped: %w", err))))
	}
	already := connect.NewError(connect.CodeAborted, "x")
	assert.Equal(t, connect.CodeAborted, connect.CodeOf(mapError(already)))
}

func TestProtoTaskShowsWaitSignalsAndOwners(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	review := at.Add(time.Hour)
	closed := at.Add(2 * time.Hour)
	task := models.Task{
		ID:        uuid.New(),
		Number:    7,
		RepoID:    uuid.New(),
		Title:     "t",
		Status:    models.StatusWaiting,
		Priority:  models.PriorityP1,
		CreatedBy: "agent:1",
		CreatedAt: at,
		UpdatedAt: at,
		Wait: &models.TaskWait{
			Kind: models.WaitTasks, Text: "w", TaskNumbers: []int64{3}, SetBy: "human:x",
			SetAt: at, ReviewAt: &review,
		},
		Signals: []models.TaskSignal{{
			Source: "sentry", ExternalID: "e", URL: "u", State: "closed", ClosedAt: &closed,
			ClosedReason: "fixed",
		}, {Source: "sentry", ExternalID: "f"}},
	}
	p := presenter{labels: noLabels{}}

	got := p.task(t.Context(), &task)

	assert.Equal(t, "T-7", got.Id)
	assert.Equal(t, "agent:1 (owner)", got.CreatedBy)
	assert.Equal(t, factoryv1.WaitKind_WAIT_KIND_TASKS, got.Wait.Kind)
	assert.Equal(t, []string{"T-3"}, got.Wait.TaskIds)
	assert.Equal(t, review.Format(time.RFC3339), got.Wait.ReviewAt)
	require.Len(t, got.Signals, 2)
	assert.Equal(t, closed.Format(time.RFC3339), got.Signals[0].ClosedAt)
	assert.Empty(t, got.Signals[1].ClosedAt)

	many := p.tasks(t.Context(), []models.Task{task})
	require.Len(t, many, 1)
	assert.Equal(t, got.CreatedBy, many[0].CreatedBy)
}

func TestDetailListsCommentsJobsAndPulls(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	task := &models.Task{ID: uuid.New(), Number: 1, Status: models.StatusDone}
	jobID := uuid.New()
	detail := &services.TaskDetail{
		Task: task,
		Comments: []models.Comment{
			{ID: uuid.New(), Author: "agent:1", Body: "b", CreatedAt: at},
		},
		Jobs: []models.Job{
			{ID: jobID, TaskNumber: 1, Status: models.JobSucceeded, Branch: "br", Outcome: "ok"},
			{ID: uuid.New(), Routine: "nightly", Status: models.JobFailed},
			{ID: uuid.New(), Routine: "", TaskNumber: 2, Status: "?"},
		},
		Pulls: []models.LinkedPullRequest{{URL: "u", State: "open", CI: "pass"}},
	}
	p := presenter{labels: noLabels{}}

	got := p.detail(t.Context(), detail)

	require.Len(t, got.Comments, 1)
	assert.Equal(t, "agent:1 (owner)", got.Comments[0].Author)
	require.Len(t, got.Jobs, 3)
	assert.Equal(t, "T-1", got.Jobs[0].TaskId)
	assert.Equal(t, factoryv1.JobStatus_JOB_STATUS_SUCCEEDED, got.Jobs[0].Status)
	assert.Empty(t, got.Jobs[1].TaskId, "a routine job has no task")
	assert.Equal(t, factoryv1.JobStatus_JOB_STATUS_UNSPECIFIED, got.Jobs[2].Status)
	require.Len(t, got.PullRequests, 1)
	assert.Equal(t, "open", got.PullRequests[0].State)

	c := p.comment(t.Context(), &detail.Comments[0])
	assert.Equal(t, "agent:1 (owner)", c.Author)
}

func TestJobStatuses(t *testing.T) {
	for s, want := range map[models.JobStatus]factoryv1.JobStatus{
		models.JobQueued:    factoryv1.JobStatus_JOB_STATUS_QUEUED,
		models.JobRunning:   factoryv1.JobStatus_JOB_STATUS_RUNNING,
		models.JobSucceeded: factoryv1.JobStatus_JOB_STATUS_SUCCEEDED,
		models.JobFailed:    factoryv1.JobStatus_JOB_STATUS_FAILED,
		models.JobCancelled: factoryv1.JobStatus_JOB_STATUS_CANCELLED,
		models.JobLost:      factoryv1.JobStatus_JOB_STATUS_LOST,
	} {
		assert.Equal(t, want, jobStatusToProto(s))
	}
}

func TestActorFromDefaultsToOther(t *testing.T) {
	assert.Equal(t, otherActor(), actorFrom(t.Context()))
	assert.False(t, otherActor().CanMoveToReady())
	assert.True(t, uiActor().CanMoveToReady())
}

func TestProtoTaskShowsWaitOnAnyStatus(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	task := models.Task{
		ID: uuid.New(), Number: 8, RepoID: uuid.New(), Title: "t",
		Status: models.StatusInReview, Priority: models.PriorityP1,
		CreatedBy: "agent:1", CreatedAt: at, UpdatedAt: at,
		Wait: &models.TaskWait{
			Kind: models.WaitOwner, Text: "decide", SetBy: "human:x", SetAt: at,
		},
	}
	got := presenter{labels: noLabels{}}.task(t.Context(), &task)

	assert.Equal(t, factoryv1.TaskStatus_TASK_STATUS_IN_REVIEW, got.Status)
	require.NotNil(t, got.Wait)
	assert.Equal(t, factoryv1.WaitKind_WAIT_KIND_OWNER, got.Wait.Kind)
}
