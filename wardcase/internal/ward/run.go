package ward

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tools.xdoubleu.com/wardcase/vm"
)

// mtimeSlack is how far a file's modification time may trail the clock: some
// filesystems stamp from a coarse clock, a few milliseconds behind.
const mtimeSlack = 50 * time.Millisecond

const (
	stateDirPerm = 0o700
	handoffPerm  = 0o600
	checkoutKey  = 16
)

// GitFunc runs git in dir and returns its standard output.
type GitFunc func(ctx context.Context, dir string, args ...string) (string, error)

// interactive is a harness that can also run on a terminal.
type interactive interface {
	vm.Harness
	Interactive(args []string) []string
}

// Runner runs a harness in the job VM on a checkout.
type Runner struct {
	Box     vm.SessionSandbox
	Secrets Secrets
	Config  Config
	// StateDir keeps the harnesses' sessions, one directory per worktree, and the
	// worktrees themselves.
	StateDir string
	// TempDir holds each run's outcome directory; empty means os.TempDir().
	TempDir string
	Git     GitFunc
	// GitEnv runs git with a token in its environment; only RunSession needs it
	// and only for a request with a token.
	GitEnv GitEnvFunc
	// GH runs gh in a directory; nil means gh is absent and pull requests go
	// unreported.
	GH       GitFunc
	NewProxy func(vm.EgressConfig) (vm.ProxyListener, error)
	In       io.Reader
	Out      io.Writer
	// Notes receives wardcase's own messages.
	Notes io.Writer
	// Terminal says In and Out are the user's terminal.
	Terminal bool
	// Ask puts a yes/no question to the user; nil means no one can answer.
	Ask func(question string) bool
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Credentials hands out the tokens of the device's [[credential]] entries; nil
	// reads the host CLIs' sessions.
	Credentials CredentialProvider
	// MCPLogin signs in the configured MCP servers that need it before an
	// interactive session's VM starts; nil asks for no sign-in.
	MCPLogin *MCPLogin
	// HostRun starts a harness on the host for Exec and returns its exit code.
	HostRun func(ctx context.Context, c HostCommand) (int, error)
	// declined are the servers whose sign-in failed or was cancelled this session.
	declined map[string]bool
	// extra is what RunSession's caller adds to each run's VM.
	extra *SessionExtra
	// skills collects the marketplaces RunSession's runs used; nil elsewhere.
	skills *skillLog
	// creds collects the credentials RunSession's runs lacked; nil elsewhere.
	creds *credLog
}

// Request is one wardcase invocation.
type Request struct {
	// Dir is the directory wardcase was started in.
	Dir string
	// Harness is the one to start with; empty means the first in Config.Order.
	Harness string
	// Args go to the harness, or are the prompt when Print is set.
	Args []string
	// Print runs the harness headless on a prompt instead of on the terminal.
	Print bool
	// InPlace runs in Dir itself instead of a worktree of its own, for an ADE that
	// already makes one per agent.
	InPlace bool
}

type outcome struct {
	code    int
	limited bool
	resets  time.Time
	// sessionID and model are what the harness's output named, or "".
	sessionID string
	model     string
}

// Run runs the request, going on to the next harness at a usage limit as the
// config allows, and returns the last harness's exit code.
func (r *Runner) Run(ctx context.Context, req Request) (int, error) {
	sess, err := r.openSession(ctx, req)
	if err != nil {
		return -1, err
	}
	defer func() { r.finish(context.WithoutCancel(ctx), sess) }()
	res, err := r.loop(ctx, sess, req, "")
	return res.code, err
}

// loopResult is how the harnesses' runs in one session ended.
type loopResult struct {
	code int
	// harness is the one that ran last.
	harness string
	// continued says an earlier harness handed over at its usage limit.
	continued bool
	// limited says the last harness stopped at its usage limit too.
	limited bool
	// sessionID and model are the last harness's, when its output named them.
	sessionID string
	model     string
}

// loop runs the request in the session's worktree, handing over at a usage limit.
// A non-empty resume continues that session of the first harness.
func (r *Runner) loop(
	ctx context.Context,
	sess session,
	req Request,
	resume string,
) (loopResult, error) {
	name := req.Harness
	if name == "" {
		name = r.Config.Order[0]
	}
	dir := req.Dir
	if sess.path != "" {
		dir = sess.path
	}
	checkout, mounts := r.workspace(ctx, dir)
	since, _ := r.Git(ctx, checkout, "rev-parse", "HEAD")
	since = strings.TrimSpace(since)
	args, prompt := req.Args, ""
	if req.Print {
		var err error
		if prompt, err = r.prompt(req.Args); err != nil {
			return loopResult{
				code: -1, harness: name, continued: false, limited: false, sessionID: "",
				model: "",
			}, err
		}
	}
	task := prompt
	out := loopResult{
		code: 0, harness: name, continued: false, limited: false, sessionID: "",
		model: "",
	}
	var spent []string
	for {
		res, runErr := r.runOnce(ctx, name, checkout, mounts, args, prompt, req.Print,
			resume)
		resume = ""
		if runErr != nil {
			out.code = -1
			return out, runErr
		}
		out.code, out.limited = res.code, res.limited
		out.sessionID, out.model = res.sessionID, res.model
		if !res.limited {
			return out, nil
		}
		var next string
		if spent, next = r.overflowTo(name, spent); next == "" ||
			!r.mayOverflow(name, next, res.resets, req.Print) {
			return out, nil
		}
		if err := r.writeHandoff(ctx, checkout, since, name, next); err != nil {
			out.code = -1
			return out, err
		}
		fmt.Fprintf(r.Notes, "wardcase: continuing in %s\n", next)
		if req.Print {
			prompt = handoffPrompt() + "\n\nThe task it was given:\n\n" + task
		} else {
			args = promptArgs(next)
		}
		name, out.harness, out.continued = next, next, true
	}
}

// savedOrFresh is the session to resume, "" when the session dir lacks it: a job
// killed mid-run never synced it back, and resuming it would fail. Only Claude
// Code's layout is known; any other harness is assumed to have its session.
func (r *Runner) savedOrFresh(name, sessionDir, id string) string {
	if id == "" || name != Claude {
		return id
	}
	pattern := filepath.Join(sessionDir, "projects", "*", filepath.Base(id)+".jsonl")
	if files, _ := filepath.Glob(pattern); len(files) > 0 {
		return id
	}
	fmt.Fprintf(r.Notes, "wardcase: no saved %s session %s; starting a fresh one\n",
		name, id)
	return ""
}

// overflowTo records name's provider as spent and picks the harness to go on to,
// "" when none is left on another provider.
func (r *Runner) overflowTo(name string, spent []string) ([]string, string) {
	provider := r.Config.providerOf(name)
	spent = append(spent, provider)
	next := r.Config.nextOff(name, spent, nil)
	if next == "" && r.Config.next(name) != "" {
		fmt.Fprintf(r.Notes, "wardcase: %s; no harness is left on another provider\n",
			LimitMessage(provider))
	}
	return spent, next
}

// prompt is the headless run's prompt: the arguments, else standard input.
func (r *Runner) prompt(args []string) (string, error) {
	if p := strings.TrimSpace(strings.Join(args, " ")); p != "" {
		return p, nil
	}
	in, err := io.ReadAll(r.In)
	if err != nil {
		return "", fmt.Errorf("read the prompt: %w", err)
	}
	if strings.TrimSpace(string(in)) == "" {
		return "", errors.New("--print needs a prompt, as arguments or on standard input")
	}
	return string(in), nil
}

// workspace is the directory mounted at /work, the repository's top level when it
// is one so git works, and the worktree's shared git directory when that lies
// outside it.
func (r *Runner) workspace(ctx context.Context, dir string) (string, []vm.Mount) {
	top, err := r.Git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil || strings.TrimSpace(top) == "" {
		return dir, nil
	}
	top = strings.TrimSpace(top)
	common, err := r.Git(ctx, top, "rev-parse", "--path-format=absolute",
		"--git-common-dir")
	common = filepath.Clean(strings.TrimSpace(common))
	if err != nil || common == "." || strings.HasPrefix(common+"/", top+"/") {
		return top, nil
	}
	return top, []vm.Mount{{Source: common, Target: common, ReadOnly: false}}
}

func (r *Runner) mayOverflow(from, to string, resets time.Time, headless bool) bool {
	why := LimitMessage(r.Config.providerOf(from))
	when := ""
	if !resets.IsZero() {
		when = " (it resets " + resets.Local().Format("Mon 15:04") + ")"
	}
	switch r.Config.Overflow {
	case OverflowAuto:
		return true
	case OverflowAsk:
		if headless || !r.Terminal || r.Ask == nil {
			fmt.Fprintf(r.Notes, "wardcase: %s%s; overflow is ask and "+
				"no one can answer here, so it stops\n", why, when)
			return false
		}
		return r.Ask(fmt.Sprintf("%s%s. Continue in %s?", why, when, to))
	default:
		fmt.Fprintf(r.Notes, "wardcase: %s%s\n", why, when)
		return false
	}
}

func promptArgs(name string) []string {
	if name == OpenCode {
		return []string{"--prompt", handoffPrompt()}
	}
	return []string{handoffPrompt()}
}

func (r *Runner) writeHandoff(
	ctx context.Context,
	checkout, since, from, to string,
) error {
	text := handoff(
		Header{Version: HandoffVersion, From: from, To: to, Base: since},
		gitState(ctx, r.Git, checkout, since),
		conversationOf(from, r.runSessionDir(checkout, from)))
	dir := r.runSessionDir(checkout, to)
	if err := os.MkdirAll(dir, stateDirPerm); err != nil {
		return fmt.Errorf("session directory: %w", err)
	}
	path := filepath.Join(dir, HandoffFile)
	if err := os.WriteFile(path, []byte(text), handoffPerm); err != nil {
		return fmt.Errorf("write the handoff: %w", err)
	}
	return nil
}

// sessionDir keeps a harness's sessions for one worktree, so --resume works.
func (r *Runner) sessionDir(checkout, name string) string {
	sum := sha256.Sum256([]byte(checkout))
	return filepath.Join(r.StateDir, hex.EncodeToString(sum[:])[:checkoutKey], name)
}

// runSessionDir is where a run keeps the harness's sessions: the caller's own
// directory when it keeps them, one for every harness so a handoff reaches the
// harness that takes over.
func (r *Runner) runSessionDir(checkout, name string) string {
	if x := r.extra; x != nil && x.SessionDir != "" {
		return x.SessionDir
	}
	return r.sessionDir(checkout, name)
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// runDirs are a run's harness session directory and outcome directory, and what
// removes the outcome directory when wardcase made it.
func (r *Runner) runDirs(checkout, name string) (string, string, func(), error) {
	sessionDir := r.runSessionDir(checkout, name)
	if err := os.MkdirAll(sessionDir, stateDirPerm); err != nil {
		return "", "", nil, fmt.Errorf("session directory: %w", err)
	}
	if x := r.extra; x != nil && x.OutcomeDir != "" {
		return sessionDir, x.OutcomeDir, func() {}, nil
	}
	outcomeDir, err := os.MkdirTemp(r.TempDir, "wardcase-outcome-")
	if err != nil {
		return "", "", nil, fmt.Errorf("outcome directory: %w", err)
	}
	return sessionDir, outcomeDir, func() { _ = os.RemoveAll(outcomeDir) }, nil
}

// execHeadless runs the harness's headless command in session, resuming resume
// when it is set, and reports how it ended.
func (r *Runner) execHeadless(
	ctx context.Context,
	session vm.SandboxSession,
	h interactive,
	prompt, resume string,
) (outcome, error) {
	execCtx, stop := context.WithCancel(ctx)
	defer stop()
	w := &limitWriter{
		h: h, out: r.Out, buf: nil, limited: false, resets: time.Time{},
		sessionID: "", model: "", toolless: "", stop: stop,
	}
	command := h.Command()
	if resume != "" {
		command = h.Resume(resume)
	}
	code, execErr := session.Exec(execCtx, command, prompt, w)
	w.flush()
	if w.toolless != "" {
		return outcome{}, fmt.Errorf("MCP server %s connected with no tools",
			w.toolless)
	}
	return outcome{
		code: code, limited: w.limited, resets: w.resets,
		sessionID: w.sessionID, model: w.model,
	}, execErr
}

func (r *Runner) runOnce(
	ctx context.Context,
	name, checkout string,
	mounts []vm.Mount,
	args []string,
	prompt string,
	headless bool,
	resume string,
) (outcome, error) {
	h, env, egress, err := r.harness(name)
	if err != nil {
		return outcome{}, err
	}
	sessionDir, outcomeDir, cleanup, err := r.runDirs(checkout, name)
	if err != nil {
		return outcome{}, err
	}
	defer cleanup()
	resume = r.savedOrFresh(name, sessionDir, resume)
	maps(env, h.SessionEnv(vm.SandboxSessionDir))
	if err = r.addMCP(ctx, &egress, env, headless, checkout); err != nil {
		return outcome{}, err
	}
	mounts = append(slices.Clone(mounts), r.addSkills(ctx, env, checkout)...)
	r.addRepoEnv(ctx, env, checkout)
	env[vm.MCPEnv] = vm.MCPOff
	if x := r.extra; x != nil {
		addChatMCP(&egress, env, x.chatRequest())
		maps(env, x.Env)
	}
	// Last: the run id names the VM, and a caller's would reuse its own VM's name.
	env["WARDCASE_RUN"] = randomID()
	proxy, err := r.NewProxy(egress)
	if err != nil {
		return outcome{}, fmt.Errorf("the egress proxy: %w", err)
	}
	spec := vm.SandboxSpec{
		CloneDir: checkout, OutcomeDir: outcomeDir, SessionDir: sessionDir,
		Env: env, Command: nil, Proxy: proxy, Stdin: "", Log: nil,
		Mounts: mounts, SkipInstall: !r.extra.install(),
	}
	session, err := r.Box.Open(ctx, spec)
	if err != nil {
		return outcome{}, fmt.Errorf("start the VM: %w", err)
	}
	defer session.Close()

	started := r.now()
	if headless {
		return r.execHeadless(ctx, session, h, prompt, resume)
	}
	attacher, ok := session.(vm.Attacher)
	if !ok {
		return outcome{}, errors.New("this sandbox cannot attach a terminal")
	}
	code, err := attacher.Attach(ctx, h.Interactive(args), r.In, r.Out, r.Terminal)
	if err != nil || name != Claude {
		return outcome{
			code: code, limited: false, resets: time.Time{}, sessionID: "", model: "",
		}, err
	}
	limited, resets := false, time.Time{}
	if t := latestTranscript(sessionDir); t != "" {
		info, statErr := os.Stat(t)
		if statErr == nil && !info.ModTime().Before(started.Add(-mtimeSlack)) {
			limited, resets = ClaudeLimited(sessionDir)
		}
	}
	return outcome{
		code: code, limited: limited, resets: resets, sessionID: "", model: "",
	}, nil
}

// harness builds the named harness, its environment and the proxy's credentials.
// Claude Code's token goes in the VM, which can send it only to Anthropic through
// the proxy (adr-0043); the other providers' keys stay on the host and the proxy adds
// them.
func (r *Runner) harness(
	name string,
) (interactive, map[string]string, vm.EgressConfig, error) {
	egress := vm.EgressConfig{
		Audit:  nil,
		Server: "", MCPToken: nil, Providers: nil, MCPServers: nil, Credentials: nil,
		MCPRejected: nil, Transport: nil,
		GoProxy: "", NPM: "", RubyGems: "", NixCache: "", NixSrc: "", GoVuln: "", Log: nil,
		FetchHosts: nil, Dial: nil,
	}
	prov, err := r.Config.HarnessProvider(name)
	if err != nil {
		return nil, nil, egress, err
	}
	key, err := r.Secrets.Get(prov.Name)
	if err != nil {
		return nil, nil, egress, secretErr(prov.Name, err)
	}
	getKey := func() (string, error) { return r.Secrets.Get(prov.Name) }
	egress.Providers = r.providerRoutes(name, prov, getKey)
	model := r.Config.HarnessModel(name)
	switch name {
	case Claude:
		env := map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": key}
		if model != "" {
			env["ANTHROPIC_MODEL"] = model
		}
		return vm.ClaudeCode{Provider: prov.Name}, env, egress, nil
	case OpenCode:
		if model == "" {
			return nil, nil, egress, errors.New("set harness.opencode.model in the config")
		}
		oc := vm.OpenCode{Model: model, Provider: prov.Name}
		return oc, map[string]string{}, egress, nil
	case Codex:
		return vm.Codex{Model: model, Provider: prov.Name}, map[string]string{}, egress, nil
	case Hermes:
		if model == "" {
			return nil, nil, egress, errors.New("set harness.hermes.model in the config")
		}
		return vm.Hermes{Model: model, Provider: prov.Name}, map[string]string{}, egress, nil
	case Gemini:
		env := map[string]string{}
		if model != "" {
			env["GEMINI_MODEL"] = model
		}
		return vm.Gemini{Provider: prov.Name}, env, egress, nil
	}
	return nil, nil, egress, fmt.Errorf("unknown harness %q", name)
}

// providerRoutes is the harness's provider as a proxy route. Claude Code's token is
// the VM's own, so its route adds none.
func (r *Runner) providerRoutes(
	name string, prov ProviderConfig, key func() (string, error),
) []vm.ProviderRoute {
	route := vm.ProviderRoute{
		Name: prov.Name, Kind: prov.Kind, URL: prov.URL, Key: key, KeyHeader: prov.KeyHeader,
	}
	if name == Claude {
		route.Key = nil
	}
	return []vm.ProviderRoute{route}
}

func secretErr(name string, err error) error {
	return fmt.Errorf("the %s secret: %w (wardcase secret set %s)", name, err, name)
}

func maps(dst, src map[string]string) {
	for k, v := range src {
		dst[k] = v
	}
}

func randomID() string {
	b := make([]byte, 6) //nolint:mnd // 12 hex characters
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// limitWriter passes a headless harness's output through and watches each line for
// its usage limit.
type limitWriter struct {
	h       vm.Harness
	out     io.Writer
	buf     []byte
	limited bool
	resets  time.Time
	// sessionID and model are the last the output named.
	sessionID string
	model     string
	// toolless names an MCP server that connected with no tools; stop is called
	// at once when it is first seen.
	toolless string
	stop     context.CancelFunc
}

func (w *limitWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.line(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
	if _, err := w.out.Write(p); err != nil {
		return 0, fmt.Errorf("write output: %w", err)
	}
	return len(p), nil
}

func (w *limitWriter) line(l []byte) {
	if id := w.h.SessionID(l); id != "" {
		w.sessionID = id
	}
	if m, ok := w.h.(vm.ModelReporter); ok {
		if model := m.Model(l); model != "" {
			w.model = model
		}
	}
	if m, ok := w.h.(vm.MCPReporter); ok && w.toolless == "" {
		if names := m.ToollessMCP(l); len(names) > 0 {
			w.toolless = names[0]
			if w.stop != nil {
				w.stop()
			}
		}
	}
	if hit, at := w.h.LimitFrom(l); hit {
		w.limited, w.resets = true, at
	}
}

func (w *limitWriter) flush() {
	if len(w.buf) > 0 {
		w.line(w.buf)
		w.buf = nil
	}
}
