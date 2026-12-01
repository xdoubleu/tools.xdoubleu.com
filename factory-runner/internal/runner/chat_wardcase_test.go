package runner_test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/factory-runner/internal/runner"
	"tools.xdoubleu.com/wardcase/acp/acptest"
)

// agentBox runs a scripted ACP agent as the harness, with no VM.
type agentBox struct {
	agent *acptest.Agent
	specs *[]runner.SandboxSpec
}

func (agentBox) Run(context.Context, runner.SandboxSpec) (int, error) { return 0, nil }

func (b agentBox) Open(
	_ context.Context, spec runner.SandboxSpec,
) (runner.SandboxSession, error) {
	if b.specs != nil {
		*b.specs = append(*b.specs, spec)
	}
	return agentSession{agent: b.agent}, nil
}

type agentSession struct{ agent *acptest.Agent }

func (agentSession) Exec(context.Context, []string, string, io.Writer) (int, error) {
	return 0, nil
}

func (s agentSession) Attach(
	ctx context.Context, _ []string, in io.Reader, out io.Writer, _ bool,
) (int, error) {
	s.agent.Serve(ctx, in, out)
	return 0, ctx.Err()
}

func (agentSession) Close() {}

func TestAChatRunsInWardcaseWithTheBoardAccountAndStreamsTheTurn(t *testing.T) {
	remote := newRemote(t)
	out, err := exec.Command(
		"git", "-C", remote, "symbolic-ref", "--short", "HEAD").Output()
	require.NoError(t, err)

	s := newChatServer(t)
	s.job.DefaultBranch = strings.TrimSpace(string(out))
	s.job.MCPClientID, s.job.MCPClientSecret = "agent-1", "board-secret-value"
	agent := acptest.New()
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	var specs []runner.SandboxSpec
	r.Sandbox = agentBox{agent: agent, specs: &specs}
	r.OpenRouterKey = func() (string, error) { return "or-key", nil }
	r.Git = &runner.Git{
		Dir: r.DataDir, RemoteURL: func(string, string) string { return remote },
		Run: nil, RunWithEnv: nil,
	}
	done := runChat(t, r)
	s.waitConns(1)

	s.say("user_message", "hello")
	var updates []runner.ChatUpdate
	require.Eventually(t, func() bool {
		u, _ := s.snapshot()
		n := 0
		for _, x := range u {
			n += len(x.Events)
		}
		return n >= 3
	}, 5*time.Second, 5*time.Millisecond)
	s.say("stopped", "")
	ended := s.waitEnded()
	require.NoError(t, <-done)

	prompts := agent.Prompts()
	require.Len(t, prompts, 1)
	assert.Contains(t, prompts[0], "factory_chat_ask", "the instructions come first")
	assert.True(t, strings.HasSuffix(prompts[0], "\n\nhello"), prompts[0])
	var kinds []string
	updates, _ = s.snapshot()
	for _, u := range updates {
		for _, e := range u.Events {
			kinds = append(kinds, e.Kind)
		}
	}
	assert.Equal(t, []string{"update", "permission", "update"}, kinds)
	assert.Contains(t, ended[0], "Nothing was left on branch agent/chat-abcd1234")
	require.NotEmpty(t, specs)
	assert.NotContains(t, specs[0].Env, "WARDCASE_MCP", "the board server stays on")
}

func TestAChatOnASandboxWithoutSessionsEndsWithTheReason(t *testing.T) {
	s := newChatServer(t)
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	r.Sandbox = nil

	done := runChat(t, r)

	ended := s.waitEnded()
	require.NoError(t, <-done)
	assert.Contains(t, ended[0], "cannot hold a chat's VM")
}

func TestALimitIsOfferedAndASwitchRequestContinuesTheChatSeeded(t *testing.T) {
	remote := newRemote(t)
	out, err := exec.Command(
		"git", "-C", remote, "symbolic-ref", "--short", "HEAD").Output()
	require.NoError(t, err)

	s := newChatServer(t)
	s.job.DefaultBranch = strings.TrimSpace(string(out))
	agent := acptest.New()
	agent.LimitError = "usage limit reached"
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	r.Sandbox = agentBox{agent: agent, specs: nil}
	r.ChatOrder = []string{"opencode", "codex", "gemini"}
	r.OpenRouterKey = func() (string, error) { return "or-key", nil }
	r.Git = &runner.Git{
		Dir: r.DataDir, RemoteURL: func(string, string) string { return remote },
		Run: nil, RunWithEnv: nil,
	}
	done := runChat(t, r)
	s.waitConns(1)

	kinds := func() []string {
		var ks []string
		u, _ := s.snapshot()
		for _, x := range u {
			for _, e := range x.Events {
				ks = append(ks, e.Kind)
			}
		}
		return ks
	}
	s.say("user_message", "hello")
	require.Eventually(t, func() bool { return slices.Contains(kinds(), "limited") },
		5*time.Second, 5*time.Millisecond)
	u, _ := s.snapshot()
	var limited string
	for _, x := range u {
		for _, e := range x.Events {
			if e.Kind == "limited" {
				limited = e.Payload
			}
		}
	}
	assert.JSONEq(t, `{"next":"gemini","resets":null}`, limited)

	agent.LimitError = ""
	s.say("switch_request", `{"harness":"opencode","model":"vendor/other"}`)
	require.Eventually(t, func() bool { return slices.Contains(kinds(), "switch") },
		10*time.Second, 5*time.Millisecond)
	s.say("user_message", "carry on")
	require.Eventually(t, func() bool { return len(agent.Prompts()) >= 2 },
		10*time.Second, 5*time.Millisecond)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	prompts := agent.Prompts()
	last := prompts[len(prompts)-1]
	assert.Contains(t, last, "hello", "the new harness is seeded with the summary")
	assert.True(t, strings.HasSuffix(last, "carry on"), last)
	assert.Contains(t, last, "factory_chat_ask", "and gets the instructions again")
}

func TestAnIdleChatInWardcaseIsPausedThenReopenedOnItsSession(t *testing.T) {
	remote := newRemote(t)
	out, err := exec.Command(
		"git", "-C", remote, "symbolic-ref", "--short", "HEAD").Output()
	require.NoError(t, err)

	s := newChatServer(t)
	s.job.DefaultBranch = strings.TrimSpace(string(out))
	agent := acptest.New()
	agent.CanLoad = true
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	r.Sandbox = agentBox{agent: agent, specs: nil}
	r.OpenRouterKey = func() (string, error) { return "or-key", nil }
	r.Git = &runner.Git{
		Dir: r.DataDir, RemoteURL: func(string, string) string { return remote },
		Run: nil, RunWithEnv: nil,
	}
	clock := newIdleClock()
	r.Sleep = clock.sleep
	done := runChat(t, r)
	s.waitConns(1)
	s.say("user_message", "hello")
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 1 },
		5*time.Second, 5*time.Millisecond)
	close(clock.fire)
	require.Eventually(t, s.paused, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, <-done)

	r.Sleep = nil
	s.mu.Lock()
	s.claimed = false
	s.frames = nil
	s.mu.Unlock()
	done = runChat(t, r)
	s.waitConns(2)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)
	assert.Equal(t, "session/load", agent.Reopened)
}

func TestAPausedChatInWardcaseLosesItsRealWorktreeWhenClosedMeanwhile(t *testing.T) {
	remote := newRemote(t)
	out, err := exec.Command(
		"git", "-C", remote, "symbolic-ref", "--short", "HEAD").Output()
	require.NoError(t, err)

	s := newChatServer(t)
	s.job.DefaultBranch = strings.TrimSpace(string(out))
	agent := acptest.New()
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	box := new(agentBox)
	box.agent = agent
	r.Sandbox = *box
	r.OpenRouterKey = func() (string, error) { return "or-key", nil }
	r.Git = &runner.Git{
		Dir: r.DataDir, RemoteURL: func(string, string) string { return remote },
		Run: nil, RunWithEnv: nil,
	}
	clock := newIdleClock()
	r.Sleep = clock.sleep
	done := runChat(t, r)
	s.waitConns(1)
	s.say("user_message", "hello")
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 1 },
		5*time.Second, 5*time.Millisecond)
	close(clock.fire)
	require.Eventually(t, s.paused, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, <-done)
	raw, err := os.ReadFile(filepath.Join(r.DataDir, "chats", chatID+".paused.json"))
	require.NoError(t, err)
	var info runner.PausedChat
	require.NoError(t, json.Unmarshal(raw, &info))
	require.DirExists(t, info.Path)

	s.mu.Lock()
	s.stoppedChats = map[string]bool{chatID: false}
	s.mu.Unlock()
	r.CleanChats(context.Background())

	assert.NoDirExists(t, info.Path)
	assert.NoFileExists(t, filepath.Join(r.DataDir, "chats", chatID+".paused.json"))
}

func TestARepolessChatInWardcaseClonesTheRepoOnAttachAndTellsTheHarness(t *testing.T) {
	remote := newRemote(t)
	s := newChatServer(t)
	repoless(s.job)
	agent := acptest.New()
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	var specs []runner.SandboxSpec
	r.Sandbox = agentBox{agent: agent, specs: &specs}
	r.OpenRouterKey = func() (string, error) { return "or-key", nil }
	r.Git = &runner.Git{
		Dir: r.DataDir, RemoteURL: func(string, string) string { return remote },
		Run: nil, RunWithEnv: nil,
	}
	done := runChat(t, r)
	s.waitConns(1)

	require.NotEmpty(t, specs)
	work := specs[0].CloneDir
	entries, err := os.ReadDir(work)
	require.NoError(t, err)
	assert.Empty(t, entries, "an empty /work")

	s.say("user_message", "what is on the board?")
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 1 },
		5*time.Second, 5*time.Millisecond)
	s.say("repo_attached", `{"owner":"xdoubleu","name":"tools.xdoubleu.com"}`)
	s.say("user_message", "now fix it")
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 2 },
		5*time.Second, 5*time.Millisecond)

	branch, err := exec.Command(
		"git", "-C", work, "rev-parse", "--abbrev-ref", "HEAD").Output()
	require.NoError(t, err)
	assert.Equal(t, "agent/chat-abcd1234", strings.TrimSpace(string(branch)))
	assert.Len(t, specs, 1, "the same VM goes on")
	prompts := agent.Prompts()
	assert.Contains(t, prompts[0], "no repo yet")
	assert.NotContains(t, prompts[1], "no repo yet")
	assert.Contains(t, prompts[1], "A repo was attached to this chat")
	assert.True(t, strings.HasSuffix(prompts[1], "now fix it"))

	s.say("stopped", "")
	ended := s.waitEnded()
	require.NoError(t, <-done)
	assert.Contains(t, ended[0], "Nothing was left on branch agent/chat-abcd1234")
}

func TestAnIdleRepolessChatInWardcaseIsPausedAndReopenedInItsScratchDirectory(
	t *testing.T,
) {
	s := newChatServer(t)
	repoless(s.job)
	agent := acptest.New()
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	var specs []runner.SandboxSpec
	r.Sandbox = agentBox{agent: agent, specs: &specs}
	r.OpenRouterKey = func() (string, error) { return "or-key", nil }
	clock := newIdleClock()
	r.Sleep = clock.sleep
	done := runChat(t, r)
	s.waitConns(1)
	s.say("user_message", "hi")
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 1 },
		5*time.Second, 5*time.Millisecond)
	s.waitUpdates(1)

	require.Eventually(t, func() bool { return clock.count() >= 2 },
		5*time.Second, 5*time.Millisecond)
	close(clock.fire)
	require.Eventually(t, s.paused, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, <-done)

	raw, err := os.ReadFile(filepath.Join(r.DataDir, "chats", chatID+".paused.json"))
	require.NoError(t, err)
	var kept runner.PausedChat
	require.NoError(t, json.Unmarshal(raw, &kept))
	assert.Empty(t, kept.Branch)
	assert.DirExists(t, kept.Path)

	s.mu.Lock()
	s.stoppedChats = map[string]bool{chatID: false}
	s.mu.Unlock()
	r.CleanChats(context.Background())
	assert.NoDirExists(t, kept.Path, "the sweep removes the scratch directory")
}

func TestAHandedOffChatInWardcaseCommitsItsLeftoversToItsBranch(t *testing.T) {
	remote := newRemote(t)
	out, err := exec.Command(
		"git", "-C", remote, "symbolic-ref", "--short", "HEAD").Output()
	require.NoError(t, err)

	s := newChatServer(t)
	s.keep = true
	s.job.DefaultBranch = strings.TrimSpace(string(out))
	agent := acptest.New()
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.OpenChat = nil
	r.Sandbox = agentBox{agent: agent, specs: nil}
	r.OpenRouterKey = func() (string, error) { return "or-key", nil }
	r.Git = &runner.Git{
		Dir: r.DataDir, RemoteURL: func(string, string) string { return remote },
		Run: nil, RunWithEnv: nil,
	}
	done := runChat(t, r)
	s.waitConns(1)
	s.say("user_message", "hello")
	require.Eventually(t, func() bool { return len(agent.Prompts()) == 1 },
		5*time.Second, 5*time.Millisecond)
	var worktree string
	walk := func(p string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() && d.Name() == ".git" {
			worktree = filepath.Dir(p)
		}
		return nil
	}
	require.NoError(t, filepath.WalkDir(r.DataDir, walk))
	require.NotEmpty(t, worktree)
	work := filepath.Join(worktree, "work.txt")
	require.NoError(t, os.WriteFile(work, []byte("x"), 0o600))

	s.say("handoff", "")
	s.say("stopped", "")
	ended := s.waitEnded()
	require.NoError(t, <-done)

	assert.Contains(t, ended[0], "committed to branch agent/chat-abcd1234")
	status, err := exec.Command("git", "-C", worktree, "status", "--porcelain").Output()
	require.NoError(t, err)
	assert.Empty(t, strings.TrimSpace(string(status)))
}
