package acp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync/atomic"
	"time"
)

// ProtocolVersion is the ACP major version wardcase speaks.
const ProtocolVersion = 1

// Option kinds of a permission request.
const (
	allowOnce   = "allow_once"
	allowAlways = "allow_always"
)

// Event is something the agent reported while a prompt ran.
type Event struct {
	// Kind is "update" for a session/update, "permission" for a permission request
	// the client answered, "limited" for a usage limit and "switch" for a move to
	// another harness.
	Kind string
	// Update is the session/update's `update` object, as the agent sent it.
	Update json.RawMessage
	// Tool is the tool call a permission request was about, as the agent sent it,
	// and Option the option that was chosen ("" when none allowed it).
	Tool   json.RawMessage
	Option string
	// Resets is when a "limited" event's usage limit lifts, zero if unknown, and
	// Harness the harness a "switch" event continues on. wardcase adds both kinds
	// itself; the agent never sends them.
	Resets  time.Time
	Harness string
}

// UpdateKind is the update's `sessionUpdate` tag, such as "agent_message_chunk".
func (e Event) UpdateKind() string {
	var u struct {
		Kind string `json:"sessionUpdate"`
	}
	_ = json.Unmarshal(e.Update, &u)
	return u.Kind
}

// Text is the text of a message chunk update, or "".
func (e Event) Text() string {
	var u struct {
		Content struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	_ = json.Unmarshal(e.Update, &u)
	return u.Content.Text
}

// Client drives one agent over a stream, answering every permission request with
// allow: the sandbox is the boundary → adr-0060.
type Client struct {
	conn        *Conn
	authMethods []string
	onEvent     func(Event)
	canLoad     bool
	canResume   bool
	replaying   atomic.Bool
}

// NewClient talks to an agent whose stdout is r and stdin is w. Call Serve, then
// Initialize.
func NewClient(r io.Reader, w io.Writer, onEvent func(Event)) *Client {
	c := &Client{
		conn: nil, authMethods: nil, onEvent: onEvent, canLoad: false, canResume: false,
		replaying: atomic.Bool{},
	}
	c.conn = NewConn(r, w, c.handle)
	return c
}

// Serve reads the agent's messages until it hangs up.
func (c *Client) Serve(ctx context.Context) error { return c.conn.Serve(ctx) }

// Done is closed once the agent's stream has ended.
func (c *Client) Done() <-chan struct{} { return c.conn.Done() }

func (c *Client) emit(e Event) {
	if c.onEvent != nil && !c.replaying.Load() {
		c.onEvent(e)
	}
}

func (c *Client) handle(
	_ context.Context, method string, params json.RawMessage,
) (any, error) {
	switch method {
	case MethodSessionUpdate:
		var p struct {
			Update json.RawMessage `json:"update"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err //nolint:wrapcheck // a JSON-RPC error to the agent
		}
		c.emit(Event{
			Kind: "update", Update: p.Update, Tool: nil, Option: "",
			Resets: time.Time{}, Harness: "",
		})
		return nil, nil //nolint:nilnil // a notification has no result
	case MethodRequestPermission:
		return c.permission(params), nil
	}
	return nil, unsupported(method)
}

type permissionOutcome struct {
	Outcome  string `json:"outcome"`
	OptionID string `json:"optionId,omitempty"`
}

// permission allows once when it can, else always; a request with no allowing
// option is cancelled.
func (c *Client) permission(params json.RawMessage) map[string]permissionOutcome {
	var p struct {
		ToolCall json.RawMessage `json:"toolCall"`
		Options  []struct {
			ID   string `json:"optionId"`
			Kind string `json:"kind"`
		} `json:"options"`
	}
	_ = json.Unmarshal(params, &p)
	chosen := ""
	for _, kind := range []string{allowOnce, allowAlways} {
		for _, o := range p.Options {
			if chosen == "" && o.Kind == kind {
				chosen = o.ID
			}
		}
	}
	c.emit(Event{Kind: "permission", Update: nil, Tool: p.ToolCall, Option: chosen,
		Resets: time.Time{}, Harness: ""})
	if chosen == "" {
		cancelled := permissionOutcome{Outcome: StopCancelled, OptionID: ""}
		return map[string]permissionOutcome{outcomeKey: cancelled}
	}
	selected := permissionOutcome{Outcome: "selected", OptionID: chosen}
	return map[string]permissionOutcome{outcomeKey: selected}
}

// Initialize negotiates the protocol. The client offers no file or terminal
// access: the agent uses its own tools inside the VM.
func (c *Client) Initialize(ctx context.Context) error {
	var res struct {
		ProtocolVersion int `json:"protocolVersion"`
		AuthMethods     []struct {
			ID string `json:"id"`
		} `json:"authMethods"`
		AgentCapabilities struct {
			LoadSession         bool `json:"loadSession"`
			SessionCapabilities struct {
				Resume *json.RawMessage `json:"resume"`
			} `json:"sessionCapabilities"`
		} `json:"agentCapabilities"`
	}
	err := c.conn.Call(ctx, MethodInitialize, map[string]any{
		KeyProtocolVersion:   ProtocolVersion,
		"clientCapabilities": map[string]any{},
		"clientInfo":         map[string]string{"name": "wardcase"},
	}, &res)
	if err != nil {
		return err
	}
	if res.ProtocolVersion != ProtocolVersion {
		return errors.New("the agent speaks a different ACP version")
	}
	c.canLoad = res.AgentCapabilities.LoadSession
	c.canResume = res.AgentCapabilities.SessionCapabilities.Resume != nil
	for _, m := range res.AuthMethods {
		c.authMethods = append(c.authMethods, m.ID)
	}
	return nil
}

// codeAuthRequired is the error an agent answers a session with before it has
// authenticated.
const codeAuthRequired = -32000

// authenticate signs the agent in with the first method it offered, which for the
// agents in the VM reads the credential from their environment.
func (c *Client) authenticate(ctx context.Context) error {
	if len(c.authMethods) == 0 {
		return errors.New("the agent wants authentication and offers no method")
	}
	return c.conn.Call(ctx, MethodAuthenticate,
		map[string]any{"methodId": c.authMethods[0]}, nil)
}

// NewSession opens a session working in cwd, which is a path inside the agent's
// VM, and returns its id.
func (c *Client) NewSession(ctx context.Context, cwd string) (string, error) {
	var res struct {
		SessionID string `json:"sessionId"`
	}
	params := map[string]any{"cwd": cwd, "mcpServers": []any{}}
	err := c.conn.Call(ctx, MethodSessionNew, params, &res)
	var rpc *RPCError
	if errors.As(err, &rpc) && rpc.Code == codeAuthRequired {
		if err = c.authenticate(ctx); err == nil {
			err = c.conn.Call(ctx, MethodSessionNew, params, &res)
		}
	}
	if err != nil {
		return "", err
	}
	if res.SessionID == "" {
		return "", errors.New("the agent returned no session id")
	}
	return res.SessionID, nil
}

// CanLoad says the agent advertised session/load at initialize, CanResume that it
// advertised session/resume.
func (c *Client) CanLoad() bool { return c.canLoad }

// CanResume: see CanLoad.
func (c *Client) CanResume() bool { return c.canResume }

// LoadSession reopens the agent's session id in cwd. The agent replays the
// conversation as updates, which are not emitted: the caller has them already.
func (c *Client) LoadSession(ctx context.Context, sessionID, cwd string) error {
	c.replaying.Store(true)
	defer c.replaying.Store(false)
	return c.reopen(ctx, MethodSessionLoad, sessionID, cwd)
}

// ResumeSession reopens the agent's session id in cwd without a replay.
func (c *Client) ResumeSession(ctx context.Context, sessionID, cwd string) error {
	return c.reopen(ctx, MethodSessionResume, sessionID, cwd)
}

func (c *Client) reopen(ctx context.Context, method, sessionID, cwd string) error {
	params := map[string]any{
		KeySessionID: sessionID, "cwd": cwd, "mcpServers": []any{},
	}
	err := c.conn.Call(ctx, method, params, nil)
	var rpc *RPCError
	if errors.As(err, &rpc) && rpc.Code == codeAuthRequired {
		if err = c.authenticate(ctx); err == nil {
			err = c.conn.Call(ctx, method, params, nil)
		}
	}
	return err
}

// Prompt sends text and returns the stop reason once the agent's turn ends; its
// updates arrive as events meanwhile.
func (c *Client) Prompt(ctx context.Context, sessionID, text string) (string, error) {
	block := map[string]string{KeyType: "text", KeyText: text}
	return c.PromptBlocks(ctx, sessionID, []map[string]string{block})
}

// PromptBlocks is Prompt with the content blocks given as they go on the wire.
func (c *Client) PromptBlocks(
	ctx context.Context, sessionID string, blocks any,
) (string, error) {
	var res struct {
		StopReason string `json:"stopReason"`
	}
	err := c.conn.Call(ctx, MethodSessionPrompt, map[string]any{
		KeySessionID: sessionID, "prompt": blocks,
	}, &res)
	return res.StopReason, err
}

// Cancel asks the agent to stop the turn in progress; the prompt then returns
// with the stop reason "cancelled".
func (c *Client) Cancel(sessionID string) error {
	return c.conn.Notify(MethodSessionCancel,
		map[string]string{KeySessionID: sessionID})
}
