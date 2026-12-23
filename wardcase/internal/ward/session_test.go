package ward_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/vm"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	id := []string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}
	all := append(slices.Clone(id), args...)
	out, err := exec.Command("git", all...).CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600))
}

// originRepo is a local repository on main, to clone from.
func originRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o600))
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	return dir
}

type sessionFixture struct {
	f      *fixture
	envs   [][]string
	origin string
}

func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()
	sf := &sessionFixture{
		f: newFixture(t, ward.OverflowOff, false), envs: nil, origin: originRepo(t),
	}
	sf.f.r.Git = ward.HostGit
	sf.f.r.GitEnv = func(
		ctx context.Context, dir string, env []string, args ...string,
	) (string, error) {
		sf.envs = append(sf.envs, env)
		return ward.HostGitEnv(ctx, dir, env, args...)
	}
	return sf
}

func (sf *sessionFixture) request(branch string) ward.SessionRequest {
	return ward.SessionRequest{
		Source: ward.Source{URL: sf.origin, Base: "main", Branch: branch, Token: ""},
		Prompt: "fix it", Harness: ward.Claude, Fallback: "", Overflow: "",
		OpenCodeModel: "", Dir: "", ResumeID: "", Extra: nil, Marketplaces: nil,
		Credentials: nil,
	}
}

func TestASessionClonesTheRepoAndRunsOnANewBranchOffTheBase(t *testing.T) {
	sf := newSessionFixture(t)
	var seen string
	sf.f.box.act = func(_ int, r run, _ io.Writer) int {
		seen = r.spec.CloneDir
		assert.FileExists(t, filepath.Join(r.spec.CloneDir, "a.txt"))
		head := gitIn(t, r.spec.CloneDir, "rev-parse", "--abbrev-ref", "HEAD")
		assert.Equal(t, "agent/one", head)
		return 0
	}
	res, err := sf.f.r.RunSession(context.Background(), sf.request("agent/one"))
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode)
	assert.Equal(t, ward.Claude, res.Harness)
	assert.False(t, res.Continued)
	assert.Equal(t, "agent/one", res.Branch)
	assert.Empty(t, res.Path, "nothing left, so the worktree is removed")
	assert.NoDirExists(t, seen)
	assert.Equal(t, "fix it", sf.f.box.runs[0].stdin)
}

func TestASessionReportsWhatItLeft(t *testing.T) {
	sf := newSessionFixture(t)
	sf.f.box.act = func(_ int, r run, _ io.Writer) int {
		write(t, r.spec.CloneDir, "new.txt")
		gitIn(t, r.spec.CloneDir, "add", "new.txt")
		gitIn(t, r.spec.CloneDir, "commit", "-q", "-m", "work")
		write(t, r.spec.CloneDir, "wip.txt")
		return 3
	}
	res, err := sf.f.r.RunSession(context.Background(), sf.request("agent/two"))
	require.NoError(t, err)
	assert.Equal(t, 3, res.ExitCode)
	assert.Equal(t, 1, res.Left.Unpushed)
	assert.Equal(t, 1, res.Left.Uncommitted)
	require.NotEmpty(t, res.Path)
	assert.DirExists(t, res.Path)
}

func TestASecondSessionReusesTheCloneAndSeesNewCommits(t *testing.T) {
	sf := newSessionFixture(t)
	_, err := sf.f.r.RunSession(context.Background(), sf.request("agent/a"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(sf.origin, "b.txt"), []byte("b"), 0o600))
	gitIn(t, sf.origin, "add", ".")
	gitIn(t, sf.origin, "commit", "-q", "-m", "second")

	sf.f.box.act = func(_ int, r run, _ io.Writer) int {
		assert.FileExists(t, filepath.Join(r.spec.CloneDir, "b.txt"))
		return 0
	}
	_, err = sf.f.r.RunSession(context.Background(), sf.request("agent/b"))
	require.NoError(t, err)
	caches, err := filepath.Glob(filepath.Join(sf.f.r.StateDir, "repos", "*", "repo"))
	require.NoError(t, err)
	assert.Len(t, caches, 1)
}

func TestABrokenCacheIsClonedAgain(t *testing.T) {
	sf := newSessionFixture(t)
	_, err := sf.f.r.RunSession(context.Background(), sf.request("agent/a"))
	require.NoError(t, err)
	caches, _ := filepath.Glob(filepath.Join(sf.f.r.StateDir, "repos", "*", "repo"))
	require.Len(t, caches, 1)
	require.NoError(t, os.RemoveAll(filepath.Join(caches[0], "objects")))

	_, err = sf.f.r.RunSession(context.Background(), sf.request("agent/b"))
	require.NoError(t, err)
}

func TestASessionNeedsTheBaseBranchToExist(t *testing.T) {
	sf := newSessionFixture(t)
	req := sf.request("agent/a")
	req.Base = "nope"
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.ErrorContains(t, err, "no branch nope")
	assert.Empty(t, sf.f.box.runs)
}

func TestATokenReachesGitInTheEnvironmentNotTheArguments(t *testing.T) {
	sf := newSessionFixture(t)
	req := sf.request("agent/a")
	req.Token = "s3cret"
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	require.NotEmpty(t, sf.envs)
	joined := strings.Join(sf.envs[0], "\n")
	assert.Contains(t, joined, "http.extraHeader")
	assert.NotContains(t, joined, "s3cret", "only its base64 form")
	for _, run := range sf.f.box.runs {
		assert.NotContains(t, strings.Join(run.command, " "), "s3cret")
		for k, v := range run.spec.Env {
			assert.NotContains(t, k+v, "s3cret")
		}
	}

	sf.f.r.GitEnv = nil
	req.Branch = "agent/b"
	_, err = sf.f.r.RunSession(context.Background(), req)
	require.ErrorContains(t, err, "GitEnv")
}

func TestAUsageLimitWithAutoContinuesOnTheFallbackInTheSameWorktree(t *testing.T) {
	sf := newSessionFixture(t)
	sf.f.r.Secrets = memSecrets{ward.SecretAnthropic: "oat", ward.SecretOpenRouter: "k"}
	req := sf.request("agent/a")
	req.Overflow, req.Fallback, req.OpenCodeModel = ward.OverflowAuto, ward.OpenCode, "v/m"
	var dirs []string
	sf.f.box.act = func(i int, r run, out io.Writer) int {
		dirs = append(dirs, r.spec.CloneDir)
		if i == 0 {
			_, _ = io.WriteString(out,
				`{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}`+"\n")
			write(t, r.spec.CloneDir, "half.txt")
			return 1
		}
		return 0
	}
	res, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, sf.f.box.runs, 2)
	assert.Equal(t, dirs[0], dirs[1], "the same worktree")
	assert.Contains(t, sf.f.box.runs[1].stdin, "wardcase-handoff.md")
	assert.Equal(t, ward.OpenCode, res.Harness)
	assert.True(t, res.Continued)
	assert.False(t, res.Limited)
	assert.Equal(t, 1, res.Left.Uncommitted)
}

func TestAUsageLimitWritesTheHandoffIntoACallersSessionDir(t *testing.T) {
	sf := newSessionFixture(t)
	sf.f.r.Secrets = memSecrets{ward.SecretAnthropic: "oat", ward.SecretOpenRouter: "k"}
	req := sf.request("agent/a")
	req.Overflow, req.Fallback, req.OpenCodeModel = ward.OverflowAuto, ward.OpenCode, "v/m"
	session := t.TempDir()
	req.Extra = &ward.SessionExtra{
		Env: nil, OutcomeDir: t.TempDir(), SessionDir: session,
		Board: nil, MCP: nil, Install: false,
	}
	sf.f.box.act = func(i int, r run, out io.Writer) int {
		assert.Equal(t, session, r.spec.SessionDir, "the caller's directory is mounted")
		if i == 0 {
			_, _ = io.WriteString(out,
				`{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}`+"\n")
			return 1
		}
		return 0
	}
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, sf.f.box.runs, 2)
	assert.FileExists(t, filepath.Join(session, ward.HandoffFile))
	assert.Contains(t, sf.f.box.runs[1].stdin, "/session/"+ward.HandoffFile)
}

func TestAUsageLimitWithOverflowOffStops(t *testing.T) {
	sf := newSessionFixture(t)
	req := sf.request("agent/a")
	req.Fallback = ward.OpenCode
	sf.f.box.act = func(_ int, _ run, out io.Writer) int {
		_, _ = io.WriteString(out,
			`{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}`+"\n")
		return 1
	}
	res, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	assert.Len(t, sf.f.box.runs, 1)
	assert.True(t, res.Limited)
	assert.False(t, res.Continued)
}

func TestASessionRequestIsValidated(t *testing.T) {
	sf := newSessionFixture(t)
	cases := map[string]func(*ward.SessionRequest){
		"harness":  func(r *ward.SessionRequest) { r.Harness = "vim" },
		"prompt":   func(r *ward.SessionRequest) { r.Prompt = "" },
		"overflow": func(r *ward.SessionRequest) { r.Overflow = "ask" },
		"twice": func(r *ward.SessionRequest) {
			r.Overflow, r.Fallback = "auto", ward.Claude
		},
		"url":    func(r *ward.SessionRequest) { r.URL = "" },
		"branch": func(r *ward.SessionRequest) { r.Branch = "" },
	}
	for name, mutate := range cases {
		req := sf.request("agent/a")
		mutate(&req)
		res, err := sf.f.r.RunSession(context.Background(), req)
		require.Error(t, err, name)
		assert.Equal(t, -1, res.ExitCode, name)
	}
	assert.Empty(t, sf.f.box.runs)
}

func TestARunnerErrorStillReportsTheWorktree(t *testing.T) {
	sf := newSessionFixture(t)
	sf.f.box.openErr = io.ErrClosedPipe
	res, err := sf.f.r.RunSession(context.Background(), sf.request("agent/a"))
	require.ErrorIs(t, err, io.ErrClosedPipe)
	assert.Equal(t, -1, res.ExitCode)
	assert.Equal(t, "agent/a", res.Branch)
}

func TestASessionInAnExistingCheckoutKeepsItAndResumes(t *testing.T) {
	sf := newSessionFixture(t)
	dir, err := filepath.EvalSymlinks(originRepo(t))
	require.NoError(t, err)
	gitIn(t, dir, "checkout", "-q", "-b", "agent/own")
	req := sf.request("agent/own")
	req.Source = ward.Source{URL: "", Base: "", Branch: "agent/own", Token: ""}
	req.Dir, req.ResumeID = dir, "s-0"
	sf.f.box.act = func(_ int, r run, _ io.Writer) int {
		assert.Equal(t, dir, r.spec.CloneDir)
		return 0
	}
	res, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, dir, res.Path, "an existing checkout is never removed")
	assert.Equal(t, "agent/own", res.Branch)
	assert.DirExists(t, dir)

	req.Branch = "other"
	_, err = sf.f.r.RunSession(context.Background(), req)
	require.ErrorContains(t, err, "not other")
}

func TestASessionInANonCheckoutFails(t *testing.T) {
	sf := newSessionFixture(t)
	req := sf.request("")
	req.Dir = t.TempDir()
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.ErrorContains(t, err, "not a git checkout")
}

func TestASessionTakesTheCallersEnvironmentAndDirectories(t *testing.T) {
	sf := newSessionFixture(t)
	outcome, sessions := t.TempDir(), t.TempDir()
	req := sf.request("agent/extra")
	req.Extra = &ward.SessionExtra{
		Env: map[string]string{"FACTORY_JOB": "j1"}, OutcomeDir: outcome,
		SessionDir: sessions, Board: nil, MCP: nil, Install: false,
	}
	sf.f.box.act = func(_ int, r run, _ io.Writer) int {
		assert.Equal(t, "j1", r.spec.Env["FACTORY_JOB"])
		assert.Equal(t, outcome, r.spec.OutcomeDir)
		assert.Equal(t, sessions, r.spec.SessionDir)
		return 0
	}
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	assert.DirExists(t, outcome, "the caller's outcome directory is kept")
}

// The run id names the session's VM and network: a caller's own (a factory job's
// VM still running) must not make this session reuse and tear down that VM.
func TestASessionGetsItsOwnRunIDOverTheCallers(t *testing.T) {
	sf := newSessionFixture(t)
	req := sf.request("agent/run-id")
	req.Extra = &ward.SessionExtra{
		Env:        map[string]string{"WARDCASE_RUN": "job-vm"},
		OutcomeDir: t.TempDir(), SessionDir: t.TempDir(),
		Board: nil, MCP: nil, Install: false,
	}
	sf.f.box.act = func(_ int, r run, _ io.Writer) int {
		assert.NotEmpty(t, r.spec.Env["WARDCASE_RUN"])
		assert.NotEqual(t, "job-vm", r.spec.Env["WARDCASE_RUN"])
		return 0
	}
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
}

func TestASessionWithABoardKeepsTheBoardServerOn(t *testing.T) {
	sf := newSessionFixture(t)
	var proxied vm.EgressConfig
	sf.f.r.NewProxy = func(cfg vm.EgressConfig) (vm.ProxyListener, error) {
		proxied = cfg
		return vm.NewEgressProxy(cfg)
	}
	req := sf.request("agent/board")
	req.Extra = &ward.SessionExtra{
		Env: nil, OutcomeDir: t.TempDir(), SessionDir: t.TempDir(),
		MCP: []vm.MCPServer{{Name: "extra", URL: "https://mcp.example/mcp",
			Token: func(context.Context) (string, error) { return "t", nil }, Rejected: nil}},
		Install: false,
		Board: &ward.Board{
			Server:   "https://board.example",
			Token:    func(context.Context) (string, error) { return "tok", nil },
			Rejected: nil,
		},
	}
	sf.f.box.act = func(_ int, r run, _ io.Writer) int {
		assert.NotEqual(t, vm.MCPOff, r.spec.Env[vm.MCPEnv])
		assert.Equal(t, "extra", r.spec.Env[vm.MCPServersEnv])
		return 0
	}
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "https://board.example", proxied.Server)
}

func TestASessionWhoseSavedSessionIsMissingStartsFresh(t *testing.T) {
	sf := newSessionFixture(t)
	req := sf.request("agent/lost")
	req.ResumeID = "gone"
	req.Extra = &ward.SessionExtra{
		Env: nil, OutcomeDir: t.TempDir(), SessionDir: t.TempDir(),
		Board: nil, MCP: nil, Install: false,
	}
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, sf.f.box.runs, 1)
	assert.NotContains(t, sf.f.box.runs[0].command, "--resume")
	assert.Contains(t, sf.f.notes.String(), "starting a fresh one")
}

func TestASessionWithASavedSessionResumesIt(t *testing.T) {
	sf := newSessionFixture(t)
	sessions := t.TempDir()
	dir := filepath.Join(sessions, "projects", "-work")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	saved := filepath.Join(dir, "kept.jsonl")
	require.NoError(t, os.WriteFile(saved, []byte("{}\n"), 0o600))
	req := sf.request("agent/kept")
	req.ResumeID = "kept"
	req.Extra = &ward.SessionExtra{
		Env: nil, OutcomeDir: t.TempDir(), SessionDir: sessions,
		Board: nil, MCP: nil, Install: false,
	}
	_, err := sf.f.r.RunSession(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, sf.f.box.runs, 1)
	assert.Contains(t, sf.f.box.runs[0].command, "--resume")
	assert.NotContains(t, sf.f.notes.String(), "fresh")
}
