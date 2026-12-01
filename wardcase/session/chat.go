package session

import (
	"context"

	"tools.xdoubleu.com/wardcase/acp"
	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/vm"
)

// Event is something the harness reported during a turn: a session/update, or a
// permission request wardcase allowed.
type Event = acp.Event

// ChatRequest is one interactive session: the harness's ACP server runs in the
// VM, on a new branch in its own worktree. OpenCode, Codex and Gemini have one.
type ChatRequest struct {
	// URL, Base, Branch and Token are as in Request.
	URL, Base, Branch, Token string
	// Scratch starts the chat with an empty directory and no repo, ignoring URL,
	// Base and Branch, until AttachRepo.
	Scratch bool
	// Harness is OpenCode, Codex or Gemini.
	Harness string
	// OpenCodeModel is the OpenRouter model id.
	OpenCodeModel string
	// Board, when set, gives the session the board's MCP server; MCP are further
	// MCP servers by name, both reached through the egress proxy.
	Board *Board
	MCP   []vm.MCPServer
	// Order is the harnesses to offer at a usage limit, in turn after Harness; those
	// without an ACP server are skipped. Without it nothing is offered.
	Order []string
	// OnEvent receives every event, one at a time, in order.
	OnEvent func(Event)
}

// Board is the board's MCP endpoint and the account the proxy reaches it with.
type Board = ward.Board

// Chat is a running interactive session. Every permission request the harness
// makes is allowed: the VM is the boundary.
type Chat struct {
	c       *ward.Chat
	harness string
}

// Start opens a Chat. The caller must Close it.
func (s *Runner) Start(ctx context.Context, req ChatRequest) (*Chat, error) {
	var source *ward.Source
	if !req.Scratch {
		source = &ward.Source{
			URL: req.URL, Base: req.Base, Branch: req.Branch, Token: req.Token,
		}
	}
	c, err := s.r.OpenChat(ctx, ward.ChatRequest{
		Source: source,
		Dir:    "", Scratch: req.Scratch, Harness: req.Harness,
		OpenCodeModel: req.OpenCodeModel,
		Board:         req.Board, MCP: req.MCP, Order: req.Order, OnEvent: req.OnEvent,
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // ward's errors name their step
	}
	return &Chat{c: c, harness: req.Harness}, nil
}

// Prompt sends text and returns the turn's stop reason ("end_turn", "cancelled",
// …) once it ends; the events arrive meanwhile.
func (c *Chat) Prompt(ctx context.Context, text string) (string, error) {
	return c.c.Prompt(ctx, text) //nolint:wrapcheck // acp's errors name the method
}

// Cancel asks the harness to stop the turn in progress; Prompt then returns the
// stop reason "cancelled".
func (c *Chat) Cancel() error {
	return c.c.Cancel() //nolint:wrapcheck // acp's errors name the method
}

// StopLimited is the stop reason Prompt returns when the harness stopped at its
// usage limit.
const StopLimited = ward.StopLimited

// Limit is a usage limit a chat stopped at: who stopped, when it lifts (zero if
// unknown) and the harness to offer next ("" when none is left).
type Limit = ward.Limit

// Limit is the usage limit the last Prompt stopped at, if it did. A "limited"
// event carries it as the turn ends.
func (c *Chat) Limit() (Limit, bool) { return c.c.Limit() }

// Switch continues the chat on another harness in the same worktree, seeded with
// a summary of the conversation; model is the OpenRouter model id for OpenCode.
// A "switch" event marks the move.
func (c *Chat) Switch(ctx context.Context, harness, model string) error {
	if err := c.c.Switch(ctx, harness, model); err != nil {
		return err //nolint:wrapcheck // ward's errors name their step
	}
	c.harness = harness
	return nil
}

// AttachRepo clones url into a Scratch chat's directory on a new branch cut from
// base, or from the default branch when base is empty, and keeps the session.
// token authenticates the host's git only. Call it between turns.
func (c *Chat) AttachRepo(
	ctx context.Context, url, base, branch, token string,
) error {
	//nolint:wrapcheck // ward's errors name their step
	return c.c.AttachRepo(ctx, ward.Source{
		URL: url, Base: base, Branch: branch, Token: token,
	})
}

// Close ends the session, destroys the VM and returns the leftover report; a
// second Close returns the same one. Result carries only the worktree's state.
func (c *Chat) Close(ctx context.Context) Result {
	left, removed := c.c.Close(ctx)
	res := Result{
		ExitCode: 0, Harness: c.harness, Continued: false, Limited: false,
		Branch: c.c.Branch(), Path: c.c.Path(), SessionID: "", Model: "", Marketplaces: nil,
		MissingCredentials: nil,
		Uncommitted:        left.Uncommitted, Unpushed: left.Unpushed,
	}
	if removed {
		res.Path = ""
	}
	return res
}

// Paused is what reopens a paused chat: the worktree path and branch, the harness
// and its own session id, and a summary of the conversation.
type Paused = ward.Paused

// Pause destroys the VM and the harness but keeps the worktree (nothing is
// finished or removed), and returns what Reopen needs. The chat is unusable
// afterwards.
func (c *Chat) Pause(ctx context.Context) Paused { return c.c.Pause(ctx) }

// Discard removes a paused or closed chat's worktree and branch, whatever they
// hold; one that is already gone is not an error.
func (s *Runner) Discard(ctx context.Context, path string) error {
	return s.r.Discard(ctx, path) //nolint:wrapcheck // ward's errors name their step
}

// Commit commits what a closed chat left uncommitted in its worktree to its
// branch and returns the branch's head; nothing is pushed.
func (s *Runner) Commit(ctx context.Context, path, message string) (string, error) {
	//nolint:wrapcheck // ward's errors name their step
	return s.r.Commit(ctx, path, message)
}

// ReopenRequest continues a paused chat: what Pause returned, plus the session's
// settings as in ChatRequest.
type ReopenRequest struct {
	Paused
	OpenCodeModel string
	Board         *Board
	MCP           []vm.MCPServer
	Order         []string
	OnEvent       func(Event)
}

// Reopen starts the VM again on a paused chat's worktree. A harness that
// advertises session/load or session/resume continues its own session (the
// replay of a load is not emitted); any other gets a new one whose first prompt
// carries the summary. The caller must Close it.
func (s *Runner) Reopen(ctx context.Context, req ReopenRequest) (*Chat, error) {
	c, err := s.r.Reopen(ctx, ward.ReopenRequest{
		ChatRequest: ward.ChatRequest{
			Source: nil, Dir: "", Scratch: false, Harness: req.Harness,
			OpenCodeModel: req.OpenCodeModel, Board: req.Board, MCP: req.MCP,
			Order: req.Order, OnEvent: req.OnEvent,
		},
		Path: req.Path, SessionID: req.SessionID, Summary: req.Summary,
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // ward's errors name their step
	}
	return &Chat{c: c, harness: req.Harness}, nil
}
