package ward

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

var errNoReopen = errors.New("the harness cannot load or resume a session")

// Paused is what reopens a paused chat: its worktree is kept, its VM and harness
// are gone.
type Paused struct {
	Path, Branch, Harness string
	// SessionID is the harness's own session id, "" when it never opened one.
	SessionID string
	// Summary is the conversation so far in the handoff format, which seeds a
	// new session when the harness cannot continue SessionID.
	Summary string
}

// ReopenRequest continues a paused chat in its worktree.
type ReopenRequest struct {
	// ChatRequest's Source and Dir are ignored: Path names the worktree.
	ChatRequest
	Path      string
	SessionID string
	Summary   string
}

type reopening struct {
	sessionID, summary string
}

// Pause destroys the VM and the harness but keeps the worktree, and returns what
// Reopen needs. The chat is unusable afterwards.
func (c *Chat) Pause(ctx context.Context) Paused {
	p := Paused{
		Path: c.sess.path, Branch: c.sess.branch, Harness: c.harness,
		SessionID: c.id, Summary: "",
	}
	c.closeOnce.Do(func() {
		c.mu.Lock()
		prior := c.prior
		c.mu.Unlock()
		text := handoff(
			Header{Version: HandoffVersion, From: c.harness, To: c.harness, Base: ""},
			gitState(ctx, c.r.Git, c.dir, ""), c.tape.conversation())
		p.Summary = strings.TrimSpace(prior + "\n\n" + text)
		c.shutdown()
	})
	return p
}

// Reopen starts a VM again on the worktree of a paused chat. A harness that
// advertises session/load or session/resume continues its own session; any other
// gets a new one whose first prompt carries the summary.
func (r *Runner) Reopen(ctx context.Context, req ReopenRequest) (*Chat, error) {
	if !HasACP(req.Harness) {
		return nil, fmt.Errorf("%s has no ACP server for a chat", req.Harness)
	}
	rr := *r
	if len(req.Order) > 0 {
		rr.Config.Order = req.Order
	}
	if req.OpenCodeModel != "" {
		rr.Config.OpenCode.Model = req.OpenCodeModel
	}
	rr.Git = func(ctx context.Context, dir string, args ...string) (string, error) {
		return r.Git(ctx, dir, append(safeGit(), args...)...)
	}
	sess, ok := rr.reuse(ctx, req.Path)
	if !ok && rr.isScratch(req.Path) {
		if _, err := os.Stat(req.Path); err == nil {
			sess, ok = session{path: req.Path, branch: "", home: "", plain: true}, true
		}
	}
	if !ok {
		return nil, fmt.Errorf("the worktree %s is gone", req.Path)
	}
	chat, err := rr.startChat(ctx, sess, req.ChatRequest, newTape(),
		&reopening{sessionID: req.SessionID, summary: req.Summary})
	if err != nil {
		return nil, err
	}
	chat.prior = req.Summary
	return chat, nil
}
