package ward_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/acp"
	"tools.xdoubleu.com/wardcase/acp/acptest"
	"tools.xdoubleu.com/wardcase/internal/ward"
	"tools.xdoubleu.com/wardcase/vm"
)

type events struct {
	mu sync.Mutex
	e  []acp.Event
}

func (l *events) add(e acp.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.e = append(l.e, e)
}

func (l *events) kinds() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for _, e := range l.e {
		out = append(out, e.Kind)
	}
	return out
}

func (l *events) last() acp.Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.e[len(l.e)-1]
}

// chatFixture plays OpenCode's ACP server with a scripted agent.
func newEvents() *events { return &events{mu: sync.Mutex{}, e: nil} }

func chatFixture(t *testing.T) (*sessionFixture, *acptest.Agent) {
	t.Helper()
	sf := newSessionFixture(t)
	agent := acptest.New()
	sf.f.box.stream = func(_ run, in io.Reader, out io.Writer) int {
		agent.Serve(context.Background(), in, out)
		return 0
	}
	return sf, agent
}

func chatRequest(sf *sessionFixture, log *events) ward.ChatRequest {
	return ward.ChatRequest{
		Source: &ward.Source{URL: sf.origin, Base: "main", Branch: "agent/chat", Token: ""},
		Dir:    "", Scratch: false,
		Harness: ward.OpenCode, OpenCodeModel: "", Board: nil, MCP: nil, Order: nil,
		OnEvent: log.add,
	}
}

func TestAChatRunsOpenCodesACPServerAndStreamsAPrompt(t *testing.T) {
	sf, agent := chatFixture(t)
	log := newEvents()
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, log))
	require.NoError(t, err)

	require.Len(t, sf.f.box.runs, 1)
	r := sf.f.box.runs[0]
	assert.False(t, r.tty, "ACP is JSON over a pipe, not a terminal")
	assert.Equal(t, "opencode", r.command[len(r.command)-2])
	assert.Equal(t, "vendor/model", r.command[len(r.command)-1])
	assert.Contains(t, r.command[2], "exec opencode acp")
	want, err := filepath.EvalSymlinks(chat.Path())
	require.NoError(t, err)
	got, err := filepath.EvalSymlinks(r.spec.CloneDir)
	require.NoError(t, err)
	assert.Equal(t, want, got, "the worktree, as git resolves it")
	assert.Equal(t, "agent/chat", chat.Branch())

	reason, err := chat.Prompt(ctx, "add a file")
	require.NoError(t, err)
	assert.Equal(t, "end_turn", reason)
	assert.Equal(t, []string{"add a file"}, agent.Prompts())
	assert.Equal(t, []string{"update", "permission", "update"}, log.kinds())
	assert.Contains(t, sf.f.notes.String(), "allowed a tool call (yes)")
	require.Len(t, agent.Outcomes(), 1)
	assert.Contains(t, string(agent.Outcomes()[0]), `"optionId":"yes"`)

	left, removed := chat.Close(ctx)
	assert.True(t, removed, "nothing was left")
	assert.Equal(t, 0, left.Uncommitted)
	assert.NoDirExists(t, r.spec.CloneDir)
	assert.NoDirExists(t, r.spec.OutcomeDir)
}

func TestClosingAChatReturnsWhatItLeft(t *testing.T) {
	sf, _ := chatFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	wip := filepath.Join(chat.Path(), "wip.txt")
	require.NoError(t, os.WriteFile(wip, []byte("x"), 0o600))
	gitIn(t, chat.Path(), "commit", "-q", "--allow-empty", "-m", "work")

	left, removed := chat.Close(ctx)
	assert.False(t, removed)
	assert.Equal(t, 1, left.Uncommitted)
	assert.Equal(t, 1, left.Unpushed)
	assert.DirExists(t, chat.Path())

	again, _ := chat.Close(ctx)
	assert.Equal(t, left, again, "a second close reports the same")
}

func TestAChatCanBeCancelledMidTurn(t *testing.T) {
	sf, agent := chatFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	got := make(chan string, 1)
	go func() {
		reason, _ := chat.Prompt(ctx, "wait")
		got <- reason
	}()
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 1 },
		secondish, tick)
	require.NoError(t, chat.Cancel())
	assert.Equal(t, "cancelled", <-got)
}

func TestAChatOnAHarnessWithoutACPIsRefused(t *testing.T) {
	sf, _ := chatFixture(t)
	req := chatRequest(sf, newEvents())
	req.Harness = ward.Claude
	_, err := sf.f.r.OpenChat(context.Background(), req)
	require.ErrorContains(t, err, "no ACP server")
	assert.Empty(t, sf.f.box.runs)
	assert.False(t, ward.HasACP(ward.Claude))
	assert.True(t, ward.HasACP(ward.Codex))
	assert.True(t, ward.HasACP(ward.Gemini))
	assert.True(t, ward.HasACP(ward.Hermes))
	assert.True(t, ward.HasACP(ward.OpenCode))
	assert.False(t, ward.HasACP("vim"))
}

func TestAChatWhoseServerDiesBeforeTheHandshakeSaysSo(t *testing.T) {
	sf, _ := chatFixture(t)
	sf.f.box.stream = func(_ run, _ io.Reader, out io.Writer) int {
		_, _ = io.WriteString(out, "opencode: command not found\n")
		return 127
	}
	_, err := sf.f.r.OpenChat(context.Background(), chatRequest(sf, newEvents()))
	require.ErrorContains(t, err, "ACP")
	assert.NoDirExists(t, filepath.Join(sf.f.r.StateDir, "worktrees"))
}

func TestAChatNeedsAVMThatStarts(t *testing.T) {
	sf, _ := chatFixture(t)
	sf.f.box.openErr = io.ErrClosedPipe
	_, err := sf.f.r.OpenChat(context.Background(), chatRequest(sf, newEvents()))
	require.ErrorContains(t, err, "start the VM")
}

func TestAChatFromADirectoryGetsAWorktreeOfItsCheckout(t *testing.T) {
	sf, _ := chatFixture(t)
	req := chatRequest(sf, newEvents())
	req.Source, req.Dir = nil, sf.origin
	chat, err := sf.f.r.OpenChat(context.Background(), req)
	require.NoError(t, err)
	defer chat.Close(context.Background())
	assert.True(t, strings.HasPrefix(chat.Branch(), "wardcase/"))
	assert.NotEqual(t, sf.origin, chat.Path())
}

func TestAChatNeedsItsModelAndSecret(t *testing.T) {
	sf, _ := chatFixture(t)
	req := chatRequest(sf, newEvents())
	sf.f.r.Config.OpenCode.Model = ""
	_, err := sf.f.r.OpenChat(context.Background(), req)
	require.ErrorContains(t, err, "opencode.model")
	req.OpenCodeModel = "other/model"
	chat, err := sf.f.r.OpenChat(context.Background(), req)
	require.NoError(t, err)
	defer chat.Close(context.Background())
	cmd := sf.f.box.runs[0].command
	assert.Equal(t, "other/model", cmd[len(cmd)-1])
}

const (
	secondish = 2 * time.Second
	tick      = time.Millisecond
)

func TestAChatOnCodexAndGeminiRunsTheirACPServersWithKeysOnTheHost(t *testing.T) {
	for _, tc := range []struct{ harness, secret, cmd string }{
		{ward.Codex, ward.SecretOpenAI, "exec codex-acp"},
		{ward.Gemini, ward.SecretGemini, "exec gemini --acp"},
	} {
		t.Run(tc.harness, func(t *testing.T) {
			sf, _ := chatFixture(t)
			sf.f.r.Secrets = memSecrets{tc.secret: "host-key"}
			var proxied vm.EgressConfig
			sf.f.r.NewProxy = func(cfg vm.EgressConfig) (vm.ProxyListener, error) {
				proxied = cfg
				return vm.NewEgressProxy(cfg)
			}
			req := chatRequest(sf, newEvents())
			req.Harness = tc.harness
			ctx := context.Background()

			chat, err := sf.f.r.OpenChat(ctx, req)
			require.NoError(t, err)
			defer chat.Close(ctx)

			r := sf.f.box.runs[0]
			assert.Contains(t, r.command[2], tc.cmd)
			assert.Equal(t, tc.harness, filepath.Base(r.spec.SessionDir))
			for k, v := range r.spec.Env {
				assert.NotContains(t, v, "host-key", k)
			}
			require.Len(t, proxied.Providers, 1)
			assert.NotNil(t, proxied.Providers[0].Key)
			reason, err := chat.Prompt(ctx, "hi")
			require.NoError(t, err)
			assert.Equal(t, "end_turn", reason)
		})
	}
}

func TestAGeminiChatNeedsItsSecret(t *testing.T) {
	sf, _ := chatFixture(t)
	req := chatRequest(sf, newEvents())
	req.Harness = ward.Gemini
	_, err := sf.f.r.OpenChat(context.Background(), req)
	require.ErrorIs(t, err, ward.ErrNoSecret)
}

func TestAChatGetsTheBoardAndExtraMCPServersThroughTheProxy(t *testing.T) {
	sf, _ := chatFixture(t)
	var proxied vm.EgressConfig
	sf.f.r.NewProxy = func(cfg vm.EgressConfig) (vm.ProxyListener, error) {
		proxied = cfg
		return vm.NewEgressProxy(cfg)
	}
	req := chatRequest(sf, newEvents())
	req.Board = &ward.Board{
		Server:   "https://board.example",
		Token:    func(context.Context) (string, error) { return "tok", nil },
		Rejected: nil,
	}
	req.MCP = []vm.MCPServer{{
		Name: "docs", URL: "https://docs.example/mcp", Rejected: nil,
		Token: func(context.Context) (string, error) { return "t", nil },
	}}
	ctx := context.Background()

	chat, err := sf.f.r.OpenChat(ctx, req)
	require.NoError(t, err)
	defer chat.Close(ctx)

	env := sf.f.box.runs[0].spec.Env
	assert.Equal(t, "https://board.example", proxied.Server)
	assert.NotNil(t, proxied.MCPToken)
	assert.NotEqual(t, vm.MCPOff, env[vm.MCPEnv])
	assert.Equal(t, "docs", env[vm.MCPServersEnv])
}

func TestAChatWithoutABoardHasNone(t *testing.T) {
	sf, _ := chatFixture(t)
	ctx := context.Background()

	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	assert.Equal(t, vm.MCPOff, sf.f.box.runs[0].spec.Env[vm.MCPEnv])
}

// limitFixture plays OpenCode at its usage limit, then Codex as a fresh agent.
func limitFixture(
	t *testing.T, limit string,
) (*sessionFixture, *acptest.Agent) {
	t.Helper()
	sf := newSessionFixture(t)
	sf.f.r.Config.Order = []string{ward.Claude, ward.OpenCode, ward.Codex}
	sf.f.r.Secrets = memSecrets{ward.SecretOpenRouter: "k", ward.SecretOpenAI: "host-key"}
	limited, next := acptest.New(), acptest.New()
	limited.LimitError = limit
	sf.f.box.stream = func(_ run, in io.Reader, out io.Writer) int {
		agent := limited
		if len(sf.f.box.runs) > 1 {
			agent = next
		}
		agent.Serve(context.Background(), in, out)
		return 0
	}
	return sf, next
}

func TestALimitOffersTheNextACPHarnessAndTheSwitchCarriesASummary(t *testing.T) {
	sf, next := limitFixture(t, "You've hit your usage limit")
	log := newEvents()
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, log))
	require.NoError(t, err)
	defer chat.Close(ctx)
	_, limited := chat.Limit()
	assert.False(t, limited)

	reason, err := chat.Prompt(ctx, "add a file")
	require.NoError(t, err)
	assert.Equal(t, ward.StopLimited, reason)
	limit, limited := chat.Limit()
	require.True(t, limited)
	assert.Equal(t, ward.OpenCode, limit.Harness)
	assert.Equal(t, "openrouter", limit.Provider)
	assert.Equal(t, ward.Codex, limit.Next, "claude has no ACP server; codex is next")
	assert.Equal(t, []string{"limited"}, log.kinds())

	worktree := chat.Path()
	require.NoError(t, chat.Switch(ctx, ward.Codex, ""))
	assert.Equal(t, []string{"limited", "switch"}, log.kinds())
	assert.Equal(t, ward.Codex, log.last().Harness)
	_, limited = chat.Limit()
	assert.False(t, limited)
	require.Len(t, sf.f.box.runs, 2)
	assert.Contains(t, sf.f.box.runs[1].command[2], "exec codex-acp")
	got, err := filepath.EvalSymlinks(sf.f.box.runs[1].spec.CloneDir)
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(worktree)
	require.NoError(t, err)
	assert.Equal(t, want, got, "the same worktree")

	reason, err = chat.Prompt(ctx, "carry on")
	require.NoError(t, err)
	assert.Equal(t, "end_turn", reason)
	require.Len(t, next.Prompts(), 1)
	first := next.Prompts()[0]
	assert.Contains(t, first, "# Handoff from opencode to codex")
	assert.Contains(t, first, "**User:** add a file")
	assert.True(t, strings.HasSuffix(first, "carry on"))

	_, err = chat.Prompt(ctx, "again")
	require.NoError(t, err)
	assert.Equal(t, "again", next.Prompts()[1], "only the first prompt is seeded")
}

func TestALimitErrorCarriesTheResetTime(t *testing.T) {
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	sf, _ := limitFixture(t,
		fmt.Sprintf("Claude AI usage limit reached|%d", reset.Unix()))
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	_, err = chat.Prompt(ctx, "hi")
	require.NoError(t, err)
	limit, _ := chat.Limit()
	assert.True(t, reset.Equal(limit.Resets))
}

func TestWithNoHarnessLeftTheLimitOffersNone(t *testing.T) {
	sf, _ := limitFixture(t, "insufficient credits")
	sf.f.r.Config.Order = []string{ward.Claude, ward.OpenCode}
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	reason, err := chat.Prompt(ctx, "hi")
	require.NoError(t, err)
	assert.Equal(t, ward.StopLimited, reason)
	limit, _ := chat.Limit()
	assert.Empty(t, limit.Next)
}

func TestAnotherKindOfErrorIsNotALimit(t *testing.T) {
	sf, _ := limitFixture(t, "boom")
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	_, err = chat.Prompt(ctx, "hi")
	require.ErrorContains(t, err, "boom")
	_, limited := chat.Limit()
	assert.False(t, limited)
}

func TestSwitchingToAHarnessWithoutACPIsRefused(t *testing.T) {
	sf, _ := limitFixture(t, "")
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	require.ErrorContains(t, chat.Switch(ctx, ward.Claude, ""), "no ACP server")
	assert.Len(t, sf.f.box.runs, 1)
}

func TestASwitchThatCannotStartTheNextHarnessIsAnError(t *testing.T) {
	sf, _ := limitFixture(t, "")
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	sf.f.r.Secrets = memSecrets{}
	require.Error(t, chat.Switch(ctx, ward.Gemini, ""))
}

// reopenFixture plays the first run with one agent and the reopened run with the
// other, which the caller configures.
func reopenFixture(t *testing.T) (*sessionFixture, *acptest.Agent) {
	t.Helper()
	sf := newSessionFixture(t)
	first, second := acptest.New(), acptest.New()
	sf.f.box.stream = func(_ run, in io.Reader, out io.Writer) int {
		agent := first
		if len(sf.f.box.runs) > 1 {
			agent = second
		}
		agent.Serve(context.Background(), in, out)
		return 0
	}
	return sf, second
}

func pauseAndReopen(
	t *testing.T, sf *sessionFixture,
) (*ward.Chat, ward.Paused, *events) {
	t.Helper()
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	_, err = chat.Prompt(ctx, "add a file")
	require.NoError(t, err)

	paused := chat.Pause(ctx)
	assert.DirExists(t, paused.Path, "the worktree is kept")
	assert.Equal(t, ward.OpenCode, paused.Harness)
	assert.Equal(t, "s1", paused.SessionID)
	assert.NotEmpty(t, paused.Branch)
	assert.Contains(t, paused.Summary, "**User:** add a file")

	log := newEvents()
	req := chatRequest(sf, log)
	again, err := sf.f.r.Reopen(ctx, ward.ReopenRequest{
		ChatRequest: req, Path: paused.Path, SessionID: paused.SessionID,
		Summary: paused.Summary,
	})
	require.NoError(t, err)
	t.Cleanup(func() { again.Close(ctx) })
	require.Len(t, sf.f.box.runs, 2)
	assert.Equal(t, paused.Path, again.Path())
	return again, paused, log
}

func TestAPausedChatReopensWithSessionLoad(t *testing.T) {
	sf, second := reopenFixture(t)
	second.CanLoad, second.CanResume = true, true
	again, paused, log := pauseAndReopen(t, sf)

	assert.Equal(t, "session/load", second.Reopened)
	assert.Equal(t, paused.SessionID, second.ReopenedID)
	assert.Empty(t, log.kinds(), "the replayed history is not emitted")

	_, err := again.Prompt(context.Background(), "carry on")
	require.NoError(t, err)
	assert.Equal(t, []string{"carry on"}, second.Prompts(), "no seed")
}

func TestAPausedChatReopensWithSessionResume(t *testing.T) {
	sf, second := reopenFixture(t)
	second.CanResume = true
	again, _, _ := pauseAndReopen(t, sf)

	assert.Equal(t, "session/resume", second.Reopened)
	_, err := again.Prompt(context.Background(), "carry on")
	require.NoError(t, err)
	assert.Equal(t, []string{"carry on"}, second.Prompts(), "no seed")
}

func TestAPausedChatReopensSeededWhenTheHarnessCannotContinue(t *testing.T) {
	sf, second := reopenFixture(t)
	again, _, _ := pauseAndReopen(t, sf)

	assert.Empty(t, second.Reopened)
	ctx := context.Background()
	_, err := again.Prompt(ctx, "carry on")
	require.NoError(t, err)
	first := second.Prompts()[0]
	assert.Contains(t, first, "**User:** add a file")
	assert.True(t, strings.HasSuffix(first, "carry on"))

	paused := again.Pause(ctx)
	assert.Contains(t, paused.Summary, "**User:** add a file", "kept across pauses")
	assert.Contains(t, paused.Summary, "**User:** carry on")
}

func TestReopeningAGoneWorktreeOrAHarnessWithoutACPFails(t *testing.T) {
	sf, _ := chatFixture(t)
	ctx := context.Background()
	req := chatRequest(sf, newEvents())
	_, err := sf.f.r.Reopen(ctx, ward.ReopenRequest{
		ChatRequest: req, Path: filepath.Join(t.TempDir(), "gone"),
		SessionID: "", Summary: "",
	})
	require.ErrorContains(t, err, "is gone")

	req.Harness = ward.Claude
	_, err = sf.f.r.Reopen(ctx, ward.ReopenRequest{
		ChatRequest: req, Path: "", SessionID: "", Summary: "",
	})
	require.ErrorContains(t, err, "no ACP server")
}

func scratchRequest(log *events) ward.ChatRequest {
	return ward.ChatRequest{
		Source: nil, Dir: "", Scratch: true,
		Harness: ward.OpenCode, OpenCodeModel: "", Board: nil, MCP: nil, Order: nil,
		OnEvent: log.add,
	}
}

func TestAScratchChatStartsInAnEmptyDirectoryAndLeavesNothing(t *testing.T) {
	sf, _ := chatFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, scratchRequest(newEvents()))
	require.NoError(t, err)

	dir := sf.f.box.runs[0].spec.CloneDir
	assert.Equal(t, chat.Path(), dir)
	assert.Empty(t, chat.Branch())
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "an empty /work")
	assert.Equal(t, filepath.Join(sf.f.r.StateDir, "scratch"), filepath.Dir(dir))

	left, removed := chat.Close(ctx)
	assert.True(t, removed)
	assert.Equal(t, 0, left.Uncommitted)
	assert.NoDirExists(t, dir)
}

func TestAttachingARepoClonesItIntoTheSameDirectory(t *testing.T) {
	sf, agent := chatFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, scratchRequest(newEvents()))
	require.NoError(t, err)
	dir := chat.Path()

	require.NoError(t, chat.AttachRepo(ctx,
		ward.Source{URL: sf.origin, Base: "", Branch: "agent/chat-1", Token: "tok"}))
	assert.Equal(t, dir, chat.Path(), "the VM's /work is the same directory")
	assert.Equal(t, "agent/chat-1", chat.Branch())
	assert.FileExists(t, filepath.Join(dir, "a.txt"))
	assert.Equal(t, "agent/chat-1",
		strings.TrimSpace(gitIn(t, dir, "rev-parse", "--abbrev-ref", "HEAD")))
	require.Len(t, sf.envs, 2, "both fetches carried the token")
	assert.Contains(t, strings.Join(sf.envs[0], " "), "Authorization: Basic ")
	assert.Len(t, sf.f.box.runs, 1, "no new VM")

	_, err = chat.Prompt(ctx, "now in a repo")
	require.NoError(t, err)
	assert.Equal(t, []string{"now in a repo"}, agent.Prompts())

	require.Error(t, chat.AttachRepo(ctx,
		ward.Source{URL: sf.origin, Base: "main", Branch: "agent/other", Token: ""}),
		"a chat takes one repo")

	left, removed := chat.Close(ctx)
	assert.True(t, removed, "a clone with no work is removed")
	assert.Equal(t, 0, left.Unpushed)
	assert.NoDirExists(t, dir)
}

func TestAnAttachedChatKeepsItsWorkAndReopens(t *testing.T) {
	sf, _ := reopenFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, scratchRequest(newEvents()))
	require.NoError(t, err)

	// A scratch chat pauses and reopens too.
	paused := chat.Pause(ctx)
	assert.Empty(t, paused.Branch)
	again, err := sf.f.r.Reopen(ctx, ward.ReopenRequest{
		ChatRequest: scratchRequest(newEvents()), Path: paused.Path,
		SessionID: paused.SessionID, Summary: paused.Summary,
	})
	require.NoError(t, err)
	require.NoError(t, again.AttachRepo(ctx,
		ward.Source{URL: sf.origin, Base: "main", Branch: "agent/chat-2", Token: ""}))
	wip := filepath.Join(paused.Path, "wip.txt")
	require.NoError(t, os.WriteFile(wip, []byte("x"), 0o600))

	paused = again.Pause(ctx)
	assert.Equal(t, "agent/chat-2", paused.Branch)
	back, err := sf.f.r.Reopen(ctx, ward.ReopenRequest{
		ChatRequest: scratchRequest(newEvents()), Path: paused.Path,
		SessionID: paused.SessionID, Summary: paused.Summary,
	})
	require.NoError(t, err)
	assert.Equal(t, "agent/chat-2", back.Branch())

	left, removed := back.Close(ctx)
	assert.False(t, removed)
	assert.Equal(t, 1, left.Uncommitted)
	require.NoError(t, sf.f.r.Discard(ctx, paused.Path))
	assert.NoDirExists(t, paused.Path)
	require.NoError(t, sf.f.r.Discard(ctx, paused.Path), "already gone")
}

func TestDiscardingAScratchChatRemovesItsDirectory(t *testing.T) {
	sf, _ := chatFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, scratchRequest(newEvents()))
	require.NoError(t, err)
	paused := chat.Pause(ctx)
	require.NoError(t, sf.f.r.Discard(ctx, paused.Path))
	assert.NoDirExists(t, paused.Path)
}

func TestAttachingNeedsAScratchChatAndARepo(t *testing.T) {
	sf, _ := chatFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, scratchRequest(newEvents()))
	require.NoError(t, err)
	t.Cleanup(func() { chat.Close(ctx) })
	require.ErrorContains(t, chat.AttachRepo(ctx,
		ward.Source{URL: "", Base: "", Branch: "", Token: ""}), "needs a URL")
	missing := filepath.Join(t.TempDir(), "none")
	require.Error(t, chat.AttachRepo(ctx,
		ward.Source{URL: missing, Base: "", Branch: "agent/x", Token: ""}))

	repoChat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	t.Cleanup(func() { repoChat.Close(ctx) })
	err = repoChat.AttachRepo(ctx,
		ward.Source{URL: sf.origin, Base: "", Branch: "agent/y", Token: ""})
	require.ErrorContains(t, err, "already has a repo")
}

func TestTheChatSkipsAHarnessOnTheExhaustedProvider(t *testing.T) {
	sf, _ := limitFixture(t, "insufficient credits")
	sf.f.r.Config.Order = []string{ward.OpenCode, ward.Gemini, ward.Codex}
	sf.f.r.Config.Harness = map[string]ward.HarnessConfig{
		ward.Gemini: {Provider: "openrouter", Model: ""},
	}
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	defer chat.Close(ctx)

	_, err = chat.Prompt(ctx, "hi")
	require.NoError(t, err)
	limit, _ := chat.Limit()
	assert.Equal(t, ward.Codex, limit.Next)
	assert.Equal(t, "OpenRouter is out of credits", limit.Message)
}

func TestCommittingAClosedChatKeepsItsChangesOnItsBranch(t *testing.T) {
	sf, _ := chatFixture(t)
	ctx := context.Background()
	chat, err := sf.f.r.OpenChat(ctx, chatRequest(sf, newEvents()))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(
		filepath.Join(chat.Path(), "work.txt"), []byte("x"), 0o600))
	left, removed := chat.Close(ctx)
	require.False(t, removed)
	require.Equal(t, 1, left.Uncommitted)

	head, err := sf.f.r.Commit(ctx, chat.Path(), "Chat work")
	require.NoError(t, err)
	require.NotEmpty(t, head)
	next, err := sf.f.r.Commit(ctx, chat.Path(), "Chat work")
	require.NoError(t, err)
	assert.Equal(t, head, next, "a clean worktree is left alone")
	again, err := sf.f.r.Commit(ctx, chat.Path(), "again")
	require.NoError(t, err)
	assert.Equal(t, next, again)
	status, err := sf.f.r.Git(ctx, chat.Path(), "status", "--porcelain")
	require.NoError(t, err)
	assert.Empty(t, strings.TrimSpace(status), "the change is committed")

	_, err = sf.f.r.Commit(ctx, filepath.Join(chat.Path(), "gone"), "x")
	require.Error(t, err)
}
