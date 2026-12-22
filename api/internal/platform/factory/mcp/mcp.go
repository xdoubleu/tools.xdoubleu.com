// Package mcp serves the board's factory_ tools to agent accounts and people.
// The handlers are wardkeep's; this adapts who is calling and
// how results are shaped.
package mcp

import (
	"context"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	sharedmodels "tools.xdoubleu.com/internal/models"
	"tools.xdoubleu.com/internal/platform/factory/present"
	"tools.xdoubleu.com/internal/platform/mcptools"
	"tools.xdoubleu.com/wardkeep/boardmcp"
	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
)

// mcpAppName is the app whose grant the factory_ tools need.
const mcpAppName = "factory"

// ChatPublisher pushes a chat's new events to the sockets watching it.
type ChatPublisher = boardmcp.ChatPublisher

// Register exposes the board to agent accounts. The tools act as the agent,
// which may move a task into Ready; the move is recorded as a comment.
func Register(srv *mcp.Server, svc *services.Services, chats ChatPublisher) {
	boardmcp.Register(srv, svc, auth{},
		presenter{Presenter: present.Presenter{Labels: svc.Jobs}}, chats)
}

// auth gates a call on the factory grant and maps the account to a board actor.
type auth struct{}

func (auth) Actor(ctx context.Context, write bool) (models.Actor, error) {
	user := contexttools.GetValue[sharedmodels.User](ctx, constants.UserContextKey)
	if user == nil || user.Role == sharedmodels.RoleService {
		return models.Actor{}, errors.New("this tool is for people and agent accounts only")
	}
	gate := mcptools.RequireAppAccess
	if write {
		gate = mcptools.RequireAppWrite
	}
	if err := gate(ctx, mcpAppName); err != nil {
		return models.Actor{}, err
	}
	if user.Role != sharedmodels.RoleAgent {
		return models.Actor{
			Kind:    models.ActorHuman,
			ID:      user.ID,
			Browser: false,
			Admin:   user.Role == sharedmodels.RoleAdmin,
			Via:     "",
		}, nil
	}
	return models.Actor{
		Kind:    models.ActorAgent,
		ID:      user.ID,
		Browser: false,
		Admin:   false,
		Via:     "",
	}, nil
}

// presenter shapes results as the api's protos.
type presenter struct {
	present.Presenter
}

func (presenter) Error(err error) error { return present.MapError(err) }

func (presenter) Repos(repos []models.Repo) proto.Message {
	out := make([]*factoryv1.Repo, len(repos))
	for i := range repos {
		out[i] = present.AgentRepo(&repos[i])
	}
	return &factoryv1.ListReposResponse{Repos: out}
}

func (p presenter) Tasks(ctx context.Context, board *services.Board) proto.Message {
	limited := ""
	if board.LimitedUntil != nil {
		limited = board.LimitedUntil.UTC().Format(time.RFC3339)
	}
	return &factoryv1.ListTasksResponse{
		Tasks: p.Presenter.Tasks(ctx, board.Tasks), PickupPaused: board.PickupPaused,
		ClaudeLimitedUntil: limited, QueueStalled: board.QueueStalled,
		//nolint:gosec // a small count
		LingeringPullRequests: int32(len(board.LingeringGate)),
		LingeringPulls:        present.LingeringPulls(board.LingeringGate),
		TaskJobs:              present.TaskJobs(board.TaskJobs),
	}
}

func (p presenter) Detail(ctx context.Context, d *services.TaskDetail) proto.Message {
	return p.Presenter.Detail(ctx, d)
}

func (presenter) Job(job *models.Job, events []models.JobEvent) proto.Message {
	return &factoryv1.GetJobResponse{
		Job:    present.ProtoJob(job),
		Events: present.ProtoJobEvents(events),
	}
}

func (p presenter) Created(ctx context.Context, t *models.Task) proto.Message {
	return &factoryv1.CreateTaskResponse{Task: p.Task(ctx, t)}
}

func (p presenter) Commented(ctx context.Context, c *models.Comment) proto.Message {
	return &factoryv1.AddCommentResponse{Comment: p.Comment(ctx, c)}
}

func (p presenter) Moved(ctx context.Context, t *models.Task) proto.Message {
	return &factoryv1.MoveTaskResponse{Task: p.Task(ctx, t)}
}

func (p presenter) Updated(ctx context.Context, t *models.Task) proto.Message {
	return &factoryv1.UpdateTaskResponse{Task: p.Task(ctx, t)}
}

func (presenter) Routines(routines []models.Routine) proto.Message {
	out := make([]*factoryv1.Routine, len(routines))
	for i := range routines {
		out[i] = present.ProtoRoutine(&routines[i])
	}
	return &factoryv1.ListRoutinesResponse{Routines: out}
}

func (presenter) RoutineSaved(r *models.Routine) proto.Message {
	return &factoryv1.SaveRoutineResponse{Routine: present.ProtoRoutine(r)}
}

func (presenter) RoutineRun(job *models.Job) proto.Message {
	return &factoryv1.RunRoutineResponse{Job: present.ProtoJob(job)}
}

func (presenter) RoutineDeleted() proto.Message {
	return &factoryv1.DeleteRoutineResponse{}
}

var (
	_ boardmcp.ErrorPresenter   = presenter{Presenter: present.Presenter{Labels: nil}}
	_ boardmcp.LookupPresenter  = presenter{Presenter: present.Presenter{Labels: nil}}
	_ boardmcp.TaskPresenter    = presenter{Presenter: present.Presenter{Labels: nil}}
	_ boardmcp.RoutinePresenter = presenter{Presenter: present.Presenter{Labels: nil}}
)
