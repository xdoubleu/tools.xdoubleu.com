// Package boardmcp serves the board's factory_ tools over MCP. Who is calling and
// how a result is shaped belong to the host (the hosted api, the local app), so
// both serve one set of handlers.
package boardmcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
)

// Auth says who a tool call is.
type Auth interface {
	// Actor is the caller as a board actor, or an error when it may not use the
	// tool; write is set for a tool that changes the board.
	Actor(ctx context.Context, write bool) (models.Actor, error)
}

// ErrorPresenter maps a service error to the one the caller sees.
type ErrorPresenter interface {
	Error(err error) error
}

// LookupPresenter shapes the repos and jobs read beside the board.
type LookupPresenter interface {
	Repos(repos []models.Repo) proto.Message
	Job(job *models.Job, events []models.JobEvent) proto.Message
}

// TaskPresenter shapes what the task tools return.
type TaskPresenter interface {
	Tasks(ctx context.Context, board *services.Board) proto.Message
	Detail(ctx context.Context, detail *services.TaskDetail) proto.Message
	Created(ctx context.Context, task *models.Task) proto.Message
	Commented(ctx context.Context, comment *models.Comment) proto.Message
	Moved(ctx context.Context, task *models.Task) proto.Message
	Updated(ctx context.Context, task *models.Task) proto.Message
}

// RoutinePresenter shapes what the routine tools return.
type RoutinePresenter interface {
	Routines(routines []models.Routine) proto.Message
	RoutineSaved(routine *models.Routine) proto.Message
	RoutineRun(job *models.Job) proto.Message
	RoutineDeleted() proto.Message
}

// Presenter shapes results as the host's protos and errors as its transport's.
// It is what Register takes; each tool uses one of its roles.
type Presenter interface {
	ErrorPresenter
	LookupPresenter
	TaskPresenter
	RoutinePresenter
}

// ChatPublisher pushes a chat's new events to the sockets watching it.
type ChatPublisher interface {
	Publish(id uuid.UUID)
}

// ChatAskWait is how long one factory_chat_ask call waits for the answer: well
// within the request's budget, after which the agent asks again with the ask_id.
// It is a variable so tests can shorten it.
//
//nolint:gochecknoglobals // a tunable, set only by tests
var ChatAskWait = 15 * time.Second

// StatusNames lists the board's columns for tool descriptions.
const statusNames = services.StatusNames

type tools struct {
	svc      *services.Services
	auth     Auth
	errs     ErrorPresenter
	lookups  LookupPresenter
	tasks    TaskPresenter
	routines RoutinePresenter
	chats    ChatPublisher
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
		return uuid.Nil, t.errs.Error(err)
	}
	for i := range repos {
		if strings.EqualFold(repos[i].Owner+"/"+repos[i].Name, ref) {
			return repos[i].ID, nil
		}
	}
	return uuid.Nil, errors.New("unknown repo")
}

// Register adds the factory_ tools to srv. chats may be nil for a host without
// chats, where factory_chat_ask finds no chat session anyway.
func Register(
	srv *mcp.Server, svc *services.Services, auth Auth, present Presenter,
	chats ChatPublisher,
) {
	if chats == nil {
		chats = noChats{}
	}
	t := &tools{
		svc: svc, auth: auth, chats: chats,
		errs: present, lookups: present, tasks: present, routines: present,
	}
	t.register(srv)
}

type noChats struct{}

func (noChats) Publish(uuid.UUID) {}
