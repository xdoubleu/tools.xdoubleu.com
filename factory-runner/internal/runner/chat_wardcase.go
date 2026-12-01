package runner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"tools.xdoubleu.com/wardcase/acp"
	"tools.xdoubleu.com/wardcase/session"
)

// errNoSession is a sandbox that cannot keep a VM between commands, which a chat
// needs.
var errNoSession = errors.New("this sandbox cannot hold a chat's VM")

// openWardcaseChat opens the chat in wardcase: a worktree of the repo on the
// chat's branch and the harness's ACP server in a VM, with the board as the chat's
// own account and the device's MCP servers behind the egress proxy.
func (r *JobRunner) openWardcaseChat(
	ctx context.Context,
	spec ChatSpec,
) (ChatSession, error) {
	box, ok := r.Sandbox.(SessionSandbox)
	if !ok {
		return nil, errNoSession
	}
	runner := r.wardcaseRunner(box)
	job := spec.Job
	remote := GitHubURL
	if r.Git != nil && r.Git.RemoteURL != nil {
		remote = r.Git.RemoteURL
	}
	req := session.ChatRequest{
		URL:  remote(job.RepoOwner, job.RepoName),
		Base: job.DefaultBranch, Branch: job.Branch, Token: spec.Token,
		Scratch: spec.NoRepo && spec.Reopen == nil,
		Harness: session.OpenCode, OpenCodeModel: spec.Model,
		Board: nil, MCP: spec.MCP, Order: spec.Order,
		OnEvent: func(e acp.Event) { forwardEvent(spec.OnEvent, e) },
	}
	if job.MCPClientID != "" && job.MCPClientSecret != "" {
		//nolint:exhaustruct // the token cache starts empty
		source := &MCPTokenSource{
			ServerURL: r.ServerURL, ClientID: job.MCPClientID,
			ClientSecret: job.MCPClientSecret, HTTP: nil, Now: nil,
		}
		req.Board = &session.Board{
			Server: r.ServerURL, Token: source.Token, Rejected: source.Invalidate,
		}
	}
	var chat *session.Chat
	var err error
	if p := spec.Reopen; p != nil {
		chat, err = runner.Reopen(ctx, session.ReopenRequest{
			Paused: session.Paused{
				Path: p.Path, Branch: p.Branch, Harness: p.Harness,
				SessionID: p.SessionID, Summary: p.Summary,
			},
			OpenCodeModel: req.OpenCodeModel, Board: req.Board, MCP: req.MCP,
			Order: req.Order, OnEvent: req.OnEvent,
		})
	} else {
		chat, err = runner.Start(ctx, req)
	}
	if err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	return &wardcaseChat{
		c: chat, instructions: spec.Instructions, remote: remote, branch: job.Branch,
		started: atomic.Bool{}, note: "",
	}, nil
}

// wardcaseRunner is wardcase's session runner over the chats directory.
func (r *JobRunner) wardcaseRunner(box SessionSandbox) *session.Runner {
	return session.New(session.Options{
		Box: box, Secrets: openRouterSecret{r.OpenRouterKey},
		StateDir: filepath.Join(r.DataDir, "chats"),
		TempDir:  "", Out: nil, Notes: nil, GH: nil, Marketplaces: nil,
		Credentials: nil, CredentialProvider: nil,
	})
}

// discardWardcase removes a chat's worktree and branch with wardcase.
func (r *JobRunner) discardWardcase(ctx context.Context, path string) error {
	box, ok := r.Sandbox.(SessionSandbox)
	if !ok {
		return errNoSession
	}
	return r.wardcaseRunner(box).Discard(ctx, path) //nolint:wrapcheck // names its step
}

// commitWardcase commits a chat's leftovers with wardcase.
func (r *JobRunner) commitWardcase(
	ctx context.Context, path, message string,
) (string, error) {
	box, ok := r.Sandbox.(SessionSandbox)
	if !ok {
		return "", errNoSession
	}
	//nolint:wrapcheck // names its step
	return r.wardcaseRunner(box).Commit(ctx, path, message)
}

// forwardEvent turns an ACP event into the transcript's kind and payload.
func forwardEvent(next func(kind, payload string), e acp.Event) {
	switch e.Kind {
	case "update":
		next(eventUpdate, string(e.Update))
	case "limited":
		next(eventLimited,
			fmt.Sprintf(`{"next":%q,"resets":%s}`, e.Harness, resets(e.Resets)))
	case "switch":
		next(eventSwitch, fmt.Sprintf(`{"harness":%q}`, e.Harness))
	case "permission":
		next(eventPermission,
			fmt.Sprintf(`{"tool":%s,"option":%q}`, orNull(e.Tool), e.Option))
	}
}

// resets is a limit's reset time as JSON, null when unknown.
func resets(t time.Time) string {
	if t.IsZero() {
		return "null"
	}
	return strconv.Quote(t.UTC().Format(time.RFC3339))
}

func orNull(raw []byte) string {
	if len(raw) == 0 {
		return "null"
	}
	return string(raw)
}

// wardcaseChat adapts wardcase's Chat to ChatSession.
type wardcaseChat struct {
	c            *session.Chat
	instructions string
	remote       func(owner, name string) string
	branch       string
	started      atomic.Bool
	// note is what the harness is told ahead of the next message, once.
	note string
}

// AttachRepo clones the repo into the chat's /work and tells the harness with its
// next message; a Reopen or Switch of this chat sends the plain instructions.
func (w *wardcaseChat) AttachRepo(
	ctx context.Context, owner, name, branch, token string,
) error {
	if err := w.c.AttachRepo(ctx, w.remote(owner, name), "", branch, token); err != nil {
		return err //nolint:wrapcheck // names the step
	}
	w.instructions = chatInstructions
	w.note = fmt.Sprintf(repoAttachedNote, branch, owner, name)
	return nil
}

// Prompt sends the instructions ahead of the first message.
func (w *wardcaseChat) Prompt(ctx context.Context, text string) (string, error) {
	if w.note != "" {
		text = w.note + "\n\n" + text
		w.note = ""
	}
	if !w.started.Swap(true) && w.instructions != "" {
		text = w.instructions + "\n\n" + text
	}
	return w.c.Prompt(ctx, text) //nolint:wrapcheck // names the method
}

// Switch moves the chat; the new harness gets the instructions again with its
// next prompt, since it never saw them.
func (w *wardcaseChat) Switch(ctx context.Context, harness, model string) error {
	if err := w.c.Switch(ctx, harness, model); err != nil {
		return err //nolint:wrapcheck // names the step
	}
	w.started.Store(false)
	return nil
}

func (w *wardcaseChat) Cancel() error {
	return w.c.Cancel() //nolint:wrapcheck // names the method
}

func (w *wardcaseChat) Pause(ctx context.Context) PausedChat {
	p := w.c.Pause(ctx)
	return PausedChat{
		Path: p.Path, Branch: p.Branch, Harness: p.Harness,
		SessionID: p.SessionID, Summary: p.Summary,
	}
}

func (w *wardcaseChat) Close(ctx context.Context) ChatLeft {
	res := w.c.Close(ctx)
	return ChatLeft{
		Branch: res.Branch, Path: res.Path,
		Uncommitted: res.Uncommitted, Unpushed: res.Unpushed,
	}
}

// openRouterSecret serves wardcase the one secret an OpenCode chat uses, from the
// runner's own store.
type openRouterSecret struct{ key func() (string, error) }

func (s openRouterSecret) Get(name string) (string, error) {
	if name != "openrouter" || s.key == nil {
		return "", fmt.Errorf("no secret %q on this runner", name)
	}
	return s.key()
}

// chatOrder is the harnesses wardcase offers a chat at a usage limit: the one it
// runs on, then the device's order without codex, which is never a fallback.
func chatOrder(running Harness, order []string) []string {
	if len(order) == 0 {
		return nil
	}
	first := "claude"
	if _, ok := running.(OpenCode); ok {
		first = "opencode"
	}
	out := []string{first}
	for _, h := range order {
		if h != "codex" && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}
