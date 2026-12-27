package mcptools

import (
	"context"

	"connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
)

// Tools takes the tools of one app, as gate.Router takes its routes: they are
// for the app's admins, unless they are added through Users.
type Tools struct {
	srv      *mcp.Server
	groups   access.Groups
	forUsers bool
	added    *[]Tool
}

// Tool is one tool, the group that may use it, and whether it changes something.
type Tool struct {
	Name, Open string
	Write      bool
}

// NewTools returns the tools of the app that groups open.
func NewTools(srv *mcp.Server, groups access.Groups) *Tools {
	return &Tools{srv: srv, groups: groups, forUsers: false, added: &[]Tool{}}
}

// Users opens tools to everyone who has the app.
func (t *Tools) Users() *Tools {
	next := *t
	next.forUsers = true
	return &next
}

// Added lists what was added so far.
func (t *Tools) Added() []Tool { return *t.added }

func (t *Tools) group() string {
	if t.forUsers {
		return t.groups.Users
	}
	return t.groups.Admins
}

// check refuses a caller outside the group. An agent never counts as an admin,
// and changes something only with the write level.
func (t *Tools) check(ctx context.Context, write bool) error {
	switch {
	case !t.forUsers:
		user := contexttools.GetValue[domain.User](ctx, constants.UserContextKey)
		if user != nil && user.CanManage(t.groups.Admins) {
			return nil
		}
	case t.groups.Users == "":
	case write:
		return RequireAppWrite(ctx, t.groups.Users)
	default:
		return RequireAppAccess(ctx, t.groups.Users)
	}
	return connect.NewError(connect.CodePermissionDenied, "admin access required")
}

// Add adds a tool through register, for code that can't use AddReadTool or
// AddWriteTool. Its handler has to call check first.
func (t *Tools) Add(
	name string, write bool,
	register func(srv *mcp.Server, check func(context.Context) error),
) {
	t.list(name, write)
	register(t.srv, func(ctx context.Context) error { return t.check(ctx, write) })
}

func (t *Tools) list(name string, write bool) {
	open := t.group()
	if open == "" {
		open = "nobody"
	}
	*t.added = append(*t.added, Tool{Name: name, Open: open, Write: write})
}

// AddResource adds a document programs can read.
func (t *Tools) AddResource(resource *mcp.Resource, read mcp.ResourceHandler) {
	t.list(resource.URI, false)
	t.srv.AddResource(resource, func(
		ctx context.Context, req *mcp.ReadResourceRequest,
	) (*mcp.ReadResourceResult, error) {
		if err := t.check(ctx, false); err != nil {
			return nil, err
		}
		return read(ctx, req)
	})
}

// AddReadTool adds a tool that changes nothing.
func AddReadTool[In any](
	t *Tools, name, description string,
	produce func(context.Context, In) (proto.Message, error),
) {
	addTool(t, false, name, description, produce)
}

// AddWriteTool adds a tool that changes something. These are opt-in and need a
// real justification.
func AddWriteTool[In any](
	t *Tools, name, description string,
	produce func(context.Context, In) (proto.Message, error),
) {
	addTool(t, true, name, description, produce)
}

func addTool[In any](
	t *Tools, write bool, name, description string,
	produce func(context.Context, In) (proto.Message, error),
) {
	t.list(name, write)
	//nolint:exhaustruct // name/description are the only fields tools need
	mcp.AddTool(t.srv, &mcp.Tool{Name: name, Description: description},
		func(
			ctx context.Context, _ *mcp.CallToolRequest, args In,
		) (*mcp.CallToolResult, any, error) {
			if err := t.check(ctx, write); err != nil {
				return nil, nil, err
			}
			msg, err := produce(ctx, args)
			if err != nil {
				return nil, nil, err
			}
			return Result(msg)
		})
}
