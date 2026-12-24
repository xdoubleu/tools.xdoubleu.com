// Package boardmcp serves the board's factory_ tools over MCP. Who is calling and
// how a result is shaped belong to the host (the hosted api, the local app), so
// both serve one set of handlers.
package boardmcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/services"
)

// Auth says who a tool call is.
type Auth interface {
	// Actor is the caller as a board actor, or an error when it may not use the
	// tool; write is set for a tool that changes the board.
	Actor(ctx context.Context, write bool) (domain.Actor, error)
}

// Presenter shapes results as the host's protos and errors as its transport's.
type Presenter interface {
	errorPresenter
	taskPresenter
	routinePresenter
}

// errorPresenter shapes a failed call.
type errorPresenter interface {
	// Error maps a service error to the one the caller sees.
	Error(err error) error
}

// taskPresenter shapes task results.
type taskPresenter interface {
	Repos(repos []domain.Repo) proto.Message
	Tasks(ctx context.Context, board *services.Board) proto.Message
	Detail(ctx context.Context, detail *services.TaskDetail) proto.Message
	Job(job *domain.Job, events []domain.JobEvent) proto.Message
	Created(ctx context.Context, task *domain.Task) proto.Message
	Commented(ctx context.Context, comment *domain.Comment) proto.Message
	Moved(ctx context.Context, task *domain.Task) proto.Message
	Updated(ctx context.Context, task *domain.Task) proto.Message
}

// routinePresenter shapes routine results.
type routinePresenter interface {
	Routines(routines []domain.Routine) proto.Message
	RoutineSaved(routine *domain.Routine) proto.Message
	RoutineRun(job *domain.Job) proto.Message
	RoutineDeleted() proto.Message
}

// StatusNames lists the board's columns for tool descriptions.
const statusNames = services.StatusNames

type tools struct {
	svc     *services.Services
	auth    Auth
	present Presenter
}

type argsFunc[In any] func(context.Context, In) (proto.Message, error)

// add registers a tool whose handler produces a proto result.
func add[In any](
	srv *mcp.Server, name, description string, produce argsFunc[In],
) {
	//nolint:exhaustruct // name/description are the only fields tools need
	mcp.AddTool(srv, &mcp.Tool{Name: name, Description: description},
		func(
			ctx context.Context, _ *mcp.CallToolRequest, args In,
		) (*mcp.CallToolResult, any, error) {
			msg, err := produce(ctx, args)
			if err != nil {
				return nil, nil, err
			}
			data, err := protojson.MarshalOptions{}.Marshal(msg)
			if err != nil {
				return nil, nil, err
			}
			//nolint:exhaustruct // only Content carries the tool output
			return &mcp.CallToolResult{
				//nolint:exhaustruct // TextContent needs only Text
				Content: []mcp.Content{&mcp.TextContent{Text: string(data)}},
			}, json.RawMessage(data), nil
		})
}

var errInvalidID = errors.New("invalid id")

func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, errInvalidID
	}
	return parsed, nil
}

// resolveRepo reads a repo reference: its id, or owner/name as in the git remote.
func (t *tools) resolveRepo(ctx context.Context, ref string) (uuid.UUID, error) {
	if !strings.Contains(ref, "/") {
		return parseID(ref)
	}
	repos, err := t.svc.Repos.List(ctx)
	if err != nil {
		return uuid.Nil, t.present.Error(err)
	}
	for i := range repos {
		if strings.EqualFold(repos[i].Owner+"/"+repos[i].Name, ref) {
			return repos[i].ID, nil
		}
	}
	return uuid.Nil, errors.New("unknown repo")
}

// Register adds the factory_ tools to srv.
func Register(
	srv *mcp.Server, svc *services.Services, auth Auth, present Presenter,
) {
	t := &tools{svc: svc, auth: auth, present: present}
	t.register(srv)
}
