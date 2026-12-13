package local

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/wardkeep/boardmcp"
	factoryv1 "tools.xdoubleu.com/wardkeep/gen/factory/v1"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
)

// mcpPresenter shapes the job tools' results as the board's protos.
type mcpPresenter struct{ p presenter }

var _ boardmcp.Presenter = mcpPresenter{p: presenter{labels: nil}}

func (mcpPresenter) Error(err error) error { return mapError(err) }

// Repos leaves out the setup commands and instructions, which are for the sandbox.
func (mcpPresenter) Repos(repos []models.Repo) proto.Message {
	out := make([]*factoryv1.Repo, len(repos))
	for i := range repos {
		r := &repos[i]
		out[i] = &factoryv1.Repo{
			Id: r.ID.String(), Owner: r.Owner, Name: r.Name, DefaultBranch: r.DefaultBranch,
			RequireReview: r.RequireReview,
		}
	}
	return &factoryv1.ListReposResponse{Repos: out}
}

func (m mcpPresenter) Tasks(ctx context.Context, board *services.Board) proto.Message {
	limited := ""
	if board.LimitedUntil != nil {
		limited = board.LimitedUntil.UTC().Format(time.RFC3339)
	}
	return &factoryv1.ListTasksResponse{
		Tasks: m.p.tasks(ctx, board.Tasks), PickupPaused: board.PickupPaused,
		ClaudeLimitedUntil: limited, QueueStalled: board.QueueStalled,
		LingeringPullRequests: int32(board.LingeringGate), //nolint:gosec // a small count
	}
}

func (m mcpPresenter) Detail(
	ctx context.Context, d *services.TaskDetail,
) proto.Message {
	return m.p.detail(ctx, d)
}

func (mcpPresenter) Job(job *models.Job, events []models.JobEvent) proto.Message {
	out := make([]*factoryv1.JobEvent, len(events))
	for i := range events {
		out[i] = &factoryv1.JobEvent{
			Seq:       int32(events[i].Seq), //nolint:gosec // capped per job
			Kind:      events[i].Kind,
			Payload:   events[i].Payload,
			CreatedAt: events[i].CreatedAt.Format(time.RFC3339),
		}
	}
	return &factoryv1.GetJobResponse{Job: protoJob(job), Events: out}
}

func (m mcpPresenter) Created(ctx context.Context, t *models.Task) proto.Message {
	return &factoryv1.CreateTaskResponse{Task: m.p.task(ctx, t)}
}

func (m mcpPresenter) Commented(ctx context.Context, c *models.Comment) proto.Message {
	return &factoryv1.AddCommentResponse{Comment: m.p.comment(ctx, c)}
}

func (m mcpPresenter) Moved(ctx context.Context, t *models.Task) proto.Message {
	return &factoryv1.MoveTaskResponse{Task: m.p.task(ctx, t)}
}

func (m mcpPresenter) Updated(ctx context.Context, t *models.Task) proto.Message {
	return &factoryv1.UpdateTaskResponse{Task: m.p.task(ctx, t)}
}

func protoRoutine(r *models.Routine) *factoryv1.Routine {
	out := &factoryv1.Routine{
		Name: r.Name, RepoId: r.RepoID.String(), Enabled: r.Enabled,
		IntervalMinutes: int32(r.IntervalMinutes), //nolint:gosec // capped to a month
		LastJob:         nil,
	}
	if r.LastJob != nil {
		out.LastJob = protoJob(r.LastJob)
	}
	return out
}

func (mcpPresenter) Routines(routines []models.Routine) proto.Message {
	out := make([]*factoryv1.Routine, len(routines))
	for i := range routines {
		out[i] = protoRoutine(&routines[i])
	}
	return &factoryv1.ListRoutinesResponse{Routines: out}
}

func (mcpPresenter) RoutineSaved(r *models.Routine) proto.Message {
	return &factoryv1.SaveRoutineResponse{Routine: protoRoutine(r)}
}

func (mcpPresenter) RoutineRun(job *models.Job) proto.Message {
	return &factoryv1.RunRoutineResponse{Job: protoJob(job)}
}

func (mcpPresenter) RoutineDeleted() proto.Message {
	return &factoryv1.DeleteRoutineResponse{}
}
