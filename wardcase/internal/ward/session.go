package ward

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"tools.xdoubleu.com/wardcase/vm"
)

// SessionRequest is one headless run on a branch of a repository.
type SessionRequest struct {
	Source
	// Prompt is the task.
	Prompt string
	// Harness runs first.
	Harness string
	// Fallback takes over at Harness's usage limit when Overflow is auto.
	Fallback string
	// Overflow is OverflowOff (the default) or OverflowAuto.
	Overflow string
	// OpenCodeModel is the OpenRouter model id when OpenCode runs.
	OpenCodeModel string
	// Dir runs the session in this existing checkout on its current branch
	// instead of cloning Source: no new branch, and the checkout is never removed.
	Dir string
	// ResumeID continues this session of Harness.
	ResumeID string
	// Extra adds to the session's VM; nil adds nothing.
	Extra *SessionExtra
	// Marketplaces are the skills marketplaces the session gets.
	Marketplaces []MarketplaceConfig
	// Credentials are the device's credentials the session may get.
	Credentials []CredentialConfig
}

// SessionExtra is what a caller that owns the job around the session adds to it.
type SessionExtra struct {
	// Env is added to the VM's environment, over wardcase's own.
	Env map[string]string
	// OutcomeDir is mounted as the outcome directory and kept; empty means a
	// temporary one wardcase removes.
	OutcomeDir string
	// SessionDir keeps the harness's sessions instead of wardcase's own directory
	// for the checkout, so a session an earlier run left can be resumed.
	SessionDir string
	// Board and MCP are reached through the egress proxy, for the session.
	Board *Board
	MCP   []vm.MCPServer
	// Install gives the VM the checkout's npm projects' node_modules (VM-local) and
	// runs `npm ci` for them: the caller's checkout is its own job's, not a user's.
	Install bool
}

// SessionResult is how a session ended.
type SessionResult struct {
	ExitCode int
	// Harness is the one that ran last.
	Harness string
	// Continued says Fallback took over at a usage limit.
	Continued bool
	// Limited says the last harness stopped at its usage limit.
	Limited bool
	// Branch is the session's branch; Path its worktree, empty once removed.
	Branch string
	Path   string
	// SessionID and Model are the last harness's, when its output named them.
	SessionID string
	Model     string
	// Left is what the worktree held when the run ended.
	Left Leftover
	// Marketplaces are the marketplaces the session used, at their commits.
	Marketplaces []MarketplaceUse
	// MissingCredentials are the configured credentials the session ran without
	// for want of a host sign-in.
	MissingCredentials []string
}

// Board is the board's MCP endpoint and the account the proxy reaches it with.
type Board struct {
	// Server is the API root; the endpoint is <Server>/apps/mcp.
	Server string
	// Token returns the access token to add; Rejected, when set, is called when the
	// board answers 401.
	Token    func(ctx context.Context) (string, error)
	Rejected func()
}

// addExtraMCP adds what a caller brings to the proxy: the board, or none, and
// further MCP servers by name.
func addExtraMCP(egress *vm.EgressConfig, env map[string]string, x *SessionExtra) {
	if x.Board == nil {
		env[vm.MCPEnv] = vm.MCPOff
	} else {
		// A headless run switches the board off first; the caller wants it on.
		delete(env, vm.MCPEnv)
		egress.Server = x.Board.Server
		egress.MCPToken, egress.MCPRejected = x.Board.Token, x.Board.Rejected
	}
	if len(x.MCP) == 0 {
		return
	}
	egress.MCPServers = append(egress.MCPServers, x.MCP...)
	names := make([]string, len(egress.MCPServers))
	for i, s := range egress.MCPServers {
		names[i] = s.Name
	}
	slices.Sort(names)
	env[vm.MCPServersEnv] = strings.Join(slices.Compact(names), " ")
}

// RunSession clones or reuses the cached clone of the repository, runs the
// harness headless in a new worktree of it and reports what it left.
func (r *Runner) RunSession(
	ctx context.Context,
	req SessionRequest,
) (SessionResult, error) {
	cfg, err := sessionConfig(req)
	if err != nil {
		return failed(), err
	}
	rr := *r
	rr.Config = cfg
	rr.extra = req.Extra
	rr.skills = &skillLog{mu: sync.Mutex{}, used: nil}
	rr.creds = &credLog{mu: sync.Mutex{}, missing: nil}
	rr.Git = func(ctx context.Context, dir string, args ...string) (string, error) {
		return r.Git(ctx, dir, append(safeGit(), args...)...)
	}
	var sess session
	if req.Dir != "" {
		sess, err = rr.existing(ctx, req.Dir, req.Branch)
	} else {
		sess, err = rr.checkout(ctx, req.Source)
	}
	if err != nil {
		return failed(), err
	}
	res, runErr := rr.loop(ctx, sess, Request{
		Dir: sess.path, Harness: req.Harness, Args: []string{req.Prompt},
		Print: true, InPlace: false,
	}, req.ResumeID)
	var left Leftover
	removed := false
	if req.Dir != "" {
		left = rr.inspect(context.WithoutCancel(ctx), sess)
	} else {
		left, removed = rr.finish(context.WithoutCancel(ctx), sess)
	}
	out := SessionResult{
		ExitCode: res.code, Harness: res.harness, Continued: res.continued,
		Limited: res.limited, Branch: sess.branch, Path: sess.path, Left: left,
		SessionID: res.sessionID, Model: res.model, Marketplaces: rr.skills.used,
		MissingCredentials: rr.creds.names(),
	}
	if removed {
		out.Path = ""
	}
	return out, runErr
}

// existing is the caller's own checkout on its branch, which wardcase leaves in
// place. A non-empty branch must be the one checked out.
func (r *Runner) existing(ctx context.Context, dir, branch string) (session, error) {
	top, ok := r.toplevel(ctx, dir)
	if !ok {
		return none(), fmt.Errorf("%s is not a git checkout", dir)
	}
	head, err := r.Git(ctx, top, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return none(), fmt.Errorf("read the checkout's branch: %w", err)
	}
	head = strings.TrimSpace(head)
	if head == headRef {
		return none(), errors.New("the checkout has no branch checked out")
	}
	if branch != "" && branch != head {
		return none(), fmt.Errorf("the checkout is on branch %s, not %s", head, branch)
	}
	return session{path: top, branch: head, home: top}, nil
}

func failed() SessionResult {
	return SessionResult{
		ExitCode: -1, Harness: "", Continued: false, Limited: false, Branch: "",
		SessionID: "", Model: "", Path: "", Marketplaces: nil, MissingCredentials: nil,
		Left: Leftover{Uncommitted: 0, Unpushed: 0, Own: 0, PR: "", PRURL: ""},
	}
}

func sessionConfig(req SessionRequest) (Config, error) {
	if !ValidHarness(req.Harness) {
		return Config{}, fmt.Errorf("unknown harness %q", req.Harness)
	}
	if req.Prompt == "" {
		return Config{}, errors.New("a session needs a prompt")
	}
	cfg := Config{Provider: nil, Harness: nil,
		Order: []string{req.Harness}, Overflow: OverflowOff,
		OpenCode: OpenCodeConfig{Model: req.OpenCodeModel}, MCP: nil,
		Credential: req.Credentials, Marketplace: req.Marketplaces,
	}
	switch req.Overflow {
	case "", OverflowOff:
	case OverflowAuto:
		cfg.Overflow = OverflowAuto
		if req.Fallback != "" {
			cfg.Order = append(cfg.Order, req.Fallback)
		}
	default:
		return Config{}, fmt.Errorf("overflow %q must be auto or off", req.Overflow)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// install is whether the VM installs the checkout's npm dependencies.
func (x *SessionExtra) install() bool { return x != nil && x.Install }
