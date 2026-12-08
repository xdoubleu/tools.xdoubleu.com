package runner_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/runner"
)

const (
	chatID = "cccccccc-2222-3333-4444-555555555555"
	token  = "frt_0123456789abcdef"
)

// chatServer is the server's side of one chat: the calls a runner makes for it and
// its runner socket, answered in memory.
type chatServer struct {
	t   *testing.T
	job *runner.ClaimedJob

	mu       sync.Mutex
	frames   []runner.ChatFrame
	conn     *chatConn
	afters   []int
	updates  []runner.ChatUpdate
	ended    []string
	endedAt  chan struct{}
	claimed  bool
	stop     bool
	dialCode int
	conns    int
	// keep is what EndChat says about the worktree; endErr, when set, fails it.
	keep   bool
	endErr error
	// stoppedChats is what ListStoppedChats answers, as chat id then keep; listErr,
	// when set, fails it.
	stoppedChats map[string]bool
	listErr      error
	asked        []string
}

//nolint:exhaustruct // the server starts empty
func newChatServer(t *testing.T) *chatServer {
	t.Helper()
	s := &chatServer{t: t, endedAt: make(chan struct{}, 4)}
	//nolint:exhaustruct // a chat job has these only
	s.job = &runner.ClaimedJob{
		ID: jobID, ChatID: chatID, RepoOwner: "xdoubleu", RepoName: "tools.xdoubleu.com",
		DefaultBranch: "main", Branch: "agent/chat-abcd1234",
	}
	return s
}

func (s *chatServer) ClaimJob(
	context.Context, string, int, string, string,
) (*runner.ClaimedJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claimed {
		return nil, nil //nolint:nilnil // none came in the hold
	}
	s.claimed = true
	return s.job, nil
}

func (s *chatServer) CheckIn(context.Context, string, string, string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stop, nil
}

func (*chatServer) AppendJobEvents(
	context.Context, string, string, []runner.EventLine,
) error {
	return nil
}

func (*chatServer) GetPushToken(context.Context, string, string) (string, error) {
	return "ghs_clone", nil
}

func (*chatServer) ListFinishedTasks(
	context.Context, string, []string,
) ([]string, error) {
	return nil, nil
}

func (*chatServer) AddJobComment(context.Context, string, string, string) error {
	return nil
}

func (*chatServer) CompleteJob(context.Context, string, string, runner.JobEnd) error {
	return nil
}

func (s *chatServer) EndChat(
	_ context.Context, _, id, report string,
) (bool, error) {
	assert.Equal(s.t, s.job.ChatID, id)
	s.mu.Lock()
	s.ended = append(s.ended, report)
	keep, err := s.keep, s.endErr
	s.mu.Unlock()
	s.endedAt <- struct{}{}
	return keep, err
}

func (s *chatServer) ListStoppedChats(
	_ context.Context, _ string, ids []string,
) ([]runner.StoppedChat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, ids...)
	if s.listErr != nil {
		return nil, s.listErr
	}
	var chats []runner.StoppedChat
	for id, keep := range s.stoppedChats {
		chats = append(chats, runner.StoppedChat{ChatID: id, KeepWorktree: keep})
	}
	return chats, nil
}

// chatConn is the runner's end of the chat socket.
type chatConn struct {
	s    *chatServer
	in   chan runner.ChatFrame
	done chan struct{}
	once sync.Once
}

func (c *chatConn) Read(ctx context.Context) (runner.ChatFrame, error) {
	select {
	case f := <-c.in:
		return f, nil
	case <-c.done:
		return runner.ChatFrame{}, io.EOF
	case <-ctx.Done():
		return runner.ChatFrame{}, ctx.Err()
	}
}

func (c *chatConn) Write(_ context.Context, u runner.ChatUpdate) error {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	c.s.updates = append(c.s.updates, u)
	return nil
}

func (c *chatConn) Close() { c.drop() }

func (c *chatConn) drop() { c.once.Do(func() { close(c.done) }) }

func (s *chatServer) DialChat(
	_ context.Context, tok, id string, after int,
) (runner.ChatConn, error) {
	assert.Equal(s.t, token, tok)
	assert.Equal(s.t, chatID, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dialCode != 0 {
		return nil, &runner.DialError{Status: s.dialCode}
	}
	c := &chatConn{
		s: s, in: make(chan runner.ChatFrame, 1024), done: make(chan struct{}),
		once: sync.Once{},
	}
	s.conns++
	s.afters = append(s.afters, after)
	s.conn = c
	for _, f := range s.frames {
		if f.Seq > after {
			c.in <- f
		}
	}
	// A push may repeat what the replay sent.
	if len(s.frames) > 0 {
		c.in <- s.frames[len(s.frames)-1]
	}
	c.in <- runner.ChatFrame{Seq: 0, Kind: "state", Payload: "", State: "idle"}
	return c, nil
}

// say is the person writing: kind is user_message, user_answer or stopped.
func (s *chatServer) say(kind, payload string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := runner.ChatFrame{
		Seq: len(s.frames) + 1, Kind: kind, Payload: payload, State: "",
	}
	s.frames = append(s.frames, f)
	if s.conn != nil {
		s.conn.in <- f
	}
}

func (s *chatServer) dropSocket() {
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	if c != nil {
		c.drop()
	}
}

func (s *chatServer) snapshot() ([]runner.ChatUpdate, []int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]runner.ChatUpdate(nil), s.updates...), append([]int(nil), s.afters...)
}

func (s *chatServer) waitUpdates(n int) []runner.ChatUpdate {
	s.t.Helper()
	require.Eventually(s.t, func() bool {
		u, _ := s.snapshot()
		return len(u) >= n
	}, 5*time.Second, 5*time.Millisecond)
	u, _ := s.snapshot()
	return u
}

func (s *chatServer) waitConns(n int) {
	s.t.Helper()
	require.Eventually(s.t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.conns >= n
	}, 5*time.Second, 5*time.Millisecond)
}

func (s *chatServer) waitEnded() []string {
	s.t.Helper()
	select {
	case <-s.endedAt:
	case <-time.After(5 * time.Second):
		s.t.Fatal("the runner never ended the chat")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.ended...)
}

// fakeChat is a wardcase session that answers a prompt with one update.
type fakeChat struct {
	mu        sync.Mutex
	prompts   []string
	spec      runner.ChatSpec
	hold      chan struct{}
	started   chan struct{}
	canceled  bool
	closed    int
	paused    int
	left      runner.ChatLeft
	fail      error
	switches  []string
	switchErr error
	attached  []string
	attachErr error
}

//nolint:exhaustruct // the session starts empty
func newFakeChat() *fakeChat {
	return &fakeChat{
		started: make(chan struct{}, 8),
		left:    runner.ChatLeft{Branch: "agent/chat-abcd1234"},
	}
}

func (f *fakeChat) open(
	_ context.Context,
	spec runner.ChatSpec,
) (runner.ChatSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.spec = spec
	if f.fail != nil {
		return nil, f.fail
	}
	return f, nil
}

func (f *fakeChat) Prompt(ctx context.Context, text string) (string, error) {
	f.mu.Lock()
	f.prompts = append(f.prompts, text)
	spec, hold := f.spec, f.hold
	f.mu.Unlock()
	f.started <- struct{}{}
	spec.OnEvent("update",
		`{"sessionUpdate":"agent_message_chunk","text":"re: `+text+` `+token+`"}`)
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
		}
	}
	return "end_turn", nil
}

func (f *fakeChat) Switch(_ context.Context, harness, model string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.switches = append(f.switches, harness+"/"+model)
	return f.switchErr
}

func (f *fakeChat) AttachRepo(
	_ context.Context, owner, name, branch, token string,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attached = append(f.attached, owner+"/"+name+"@"+branch+":"+token)
	return f.attachErr
}

func (f *fakeChat) Cancel() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canceled = true
	if f.hold != nil {
		close(f.hold)
		f.hold = nil
	}
	return nil
}

func (f *fakeChat) Pause(context.Context) runner.PausedChat {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paused++
	return runner.PausedChat{
		Path: "/w/chat", Branch: "agent/chat-abcd1234", Harness: "opencode",
		SessionID: "ses_1", Summary: "so far",
	}
}

func (f *fakeChat) Close(context.Context) runner.ChatLeft {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
	return f.left
}

func (f *fakeChat) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.prompts...)
}

//nolint:exhaustruct // a chat needs few of the runner's settings
func chatRunner(
	t *testing.T, s *chatServer, f *fakeChat, harness runner.Harness,
) *runner.JobRunner {
	t.Helper()
	return &runner.JobRunner{
		API: s, Token: token, Harness: harness,
		Allowed: func() ([]string, error) {
			return []string{"xdoubleu/tools.xdoubleu.com"}, nil
		},
		MCP: func() ([]runner.MCPServer, []string, error) {
			return []runner.MCPServer{{
				Name: "docs", URL: "https://docs.example/mcp", Rejected: nil,
				Token: func(context.Context) (string, error) { return "t", nil },
			}}, nil, nil
		},
		OpenChat: f.open, DataDir: t.TempDir(), CheckInEvery: 20 * time.Millisecond,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func runChat(t *testing.T, r *runner.JobRunner) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := r.Next(context.Background())
		done <- err
	}()
	return done
}

func TestAChatBridgesTheSocketToTheSessionAndReportsWhatItLeft(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	f.left = runner.ChatLeft{
		Branch: "agent/chat-abcd1234", Path: "/w/x", Uncommitted: 2, Unpushed: 1,
	}
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)

	s.say("user_message", "hello")
	updates := s.waitUpdates(1)
	assert.Equal(t, "idle", updates[len(updates)-1].State)
	s.say("stopped", "bye")
	ended := s.waitEnded()
	require.NoError(t, <-done)

	assert.Equal(t, []string{"hello"}, f.seen(), "the repeated frame is handled once")
	var events []runner.ChatEvent
	for _, u := range updates {
		events = append(events, u.Events...)
	}
	require.Len(t, events, 1)
	assert.Equal(t, "update", events[0].Kind)
	assert.Contains(t, events[0].Payload, "re: hello")
	assert.NotContains(t, events[0].Payload, token, "the device token is redacted")
	require.Len(t, ended, 1)
	assert.Contains(t, ended[0], "2 uncommitted file(s) and 1 unpushed commit(s) in /w/x")
	assert.NotContains(t, ended[0], "runner ended")
	assert.Equal(t, 1, f.closed)
	assert.Equal(t, "vendor/model", f.spec.Model)
	assert.Equal(t, "ghs_clone", f.spec.Token)
	assert.Equal(t, "agent/chat-abcd1234", f.spec.Job.Branch)
	require.Len(t, f.spec.MCP, 1, "the device's MCP servers come with the chat")
	assert.Contains(t, f.spec.Instructions, "factory_chat_ask")
	assert.Empty(t, r.RunningJobs())
}

func TestAChatReconnectsFromTheLastSeqItSaw(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)
	s.say("user_message", "one")
	s.waitUpdates(1)

	s.dropSocket()
	s.waitConns(2)
	s.say("user_message", "two")
	s.waitUpdates(2)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	_, afters := s.snapshot()
	assert.Equal(t, []int{0, 1}, afters[:2], "the second socket asks after message 1")
	assert.Equal(t, []string{"one", "two"}, f.seen())
}

func TestAStopDuringATurnCancelsItBeforeClosing(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	f.hold = make(chan struct{})
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)

	s.say("user_message", "long job")
	<-f.started
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	assert.True(t, f.canceled)
	assert.Equal(t, 1, f.closed)
}

func TestAChatTheServerSaysIsOverEndsWithTheCheckIn(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)

	s.mu.Lock()
	s.stop = true
	s.mu.Unlock()
	s.waitEnded()
	require.NoError(t, <-done)

	assert.Equal(t, 1, f.closed)
}

func TestAChatTheServerNoLongerListsEnds(t *testing.T) {
	s := newChatServer(t)
	s.dialCode = http.StatusNotFound
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)

	ended := s.waitEnded()
	require.NoError(t, <-done)

	assert.Contains(t, ended[0], "no longer lists this chat")
	assert.Equal(t, 1, f.closed)
}

func TestTheRunnerRefusesAChatItsRulesDoNotAllow(t *testing.T) {
	tests := map[string]struct {
		harness runner.Harness
		change  func(*runner.ClaimedJob)
		want    string
	}{
		"a Mac running Claude Code": {
			runner.ClaudeCode{Provider: ""}, func(*runner.ClaimedJob) {}, "no chat mode",
		},
		"a repo outside the allowlist": {
			runner.OpenCode{Model: "vendor/model", Provider: ""},
			func(j *runner.ClaimedJob) { j.RepoName = "other" }, "allowlist",
		},
		"a branch outside agent/": {
			runner.OpenCode{Model: "vendor/model", Provider: ""},
			func(j *runner.ClaimedJob) { j.Branch = "main" }, "outside",
		},
		"a chat id that is no UUID": {
			runner.OpenCode{Model: "vendor/model", Provider: ""},
			func(j *runner.ClaimedJob) { j.ChatID = "../x" }, "invalid chat id",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := newChatServer(t)
			tc.change(s.job)
			f := newFakeChat()
			r := chatRunner(t, s, f, tc.harness)

			done := runChat(t, r)

			ended := s.waitEnded()
			require.NoError(t, <-done)
			assert.Contains(t, ended[0], "Refused by the runner")
			assert.Contains(t, ended[0], tc.want)
			assert.Zero(t, f.closed, "no session was opened")
		})
	}
}

func TestAChatThatCannotStartIsEndedWithTheReason(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	f.fail = errors.New("no VM image")
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})

	done := runChat(t, r)

	ended := s.waitEnded()
	require.NoError(t, <-done)
	assert.Contains(t, ended[0], "could not start: no VM image")
}

func TestASwitchRequestMovesTheChatAndTheNextMessageContinuesIt(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	r.ChatOrder = []string{"opencode", "codex", "gemini"}
	done := runChat(t, r)
	s.waitConns(1)

	s.say("switch_request", `{"harness":"gemini","model":""}`)
	s.waitUpdates(1)
	s.say("user_message", "go on")
	require.Eventually(t, func() bool { return len(f.seen()) == 1 },
		5*time.Second, 5*time.Millisecond)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(t, []string{"gemini/"}, f.switches)
	assert.Equal(t, []string{"opencode", "gemini"}, f.spec.Order,
		"codex is never offered, and the running harness leads")
}

func TestAFailedSwitchIsReportedAsAnError(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	f.switchErr = errors.New("no ACP server")
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)

	s.say("switch_request", `not json`)
	updates := s.waitUpdates(1)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	require.Len(t, updates[0].Events, 1)
	assert.Equal(t, "error", updates[0].Events[0].Kind)
	assert.Contains(t, updates[0].Events[0].Payload, "no ACP server")
	assert.Equal(t, "idle", updates[0].State)
	assert.Equal(t, []string{"/"}, f.switches)
}

// idleClock is the sleeper of the chat's idle timer: each wait of chatIdle
// blocks until fire is closed or its own context ends.
type idleClock struct {
	fire  chan struct{}
	mu    sync.Mutex
	waits int
}

func newIdleClock() *idleClock {
	return &idleClock{fire: make(chan struct{}), mu: sync.Mutex{}, waits: 0}
}

func (c *idleClock) sleep(ctx context.Context, d time.Duration) {
	if d != 30*time.Minute {
		runner.SleepCtx(ctx, d)
		return
	}
	c.mu.Lock()
	c.waits++
	c.mu.Unlock()
	select {
	case <-c.fire:
	case <-ctx.Done():
	}
}

func (c *idleClock) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.waits
}

func (s *chatServer) paused() bool {
	updates, _ := s.snapshot()
	for _, u := range updates {
		if u.State == "paused" {
			return true
		}
	}
	return false
}

func TestAnIdleChatIsPausedAndItsReopenInfoKept(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	clock := newIdleClock()
	r.Sleep = clock.sleep
	done := runChat(t, r)
	s.waitConns(1)

	s.say("user_message", "hello")
	require.Eventually(t, func() bool { return clock.count() >= 2 },
		5*time.Second, 5*time.Millisecond, "a message resets the timer")
	close(clock.fire)
	require.Eventually(t, s.paused, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, <-done)

	s.mu.Lock()
	assert.Empty(t, s.ended, "a paused chat is not ended")
	s.mu.Unlock()
	f.mu.Lock()
	assert.Equal(t, 1, f.paused)
	assert.Equal(t, 0, f.closed)
	f.mu.Unlock()
	raw, err := os.ReadFile(filepath.Join(r.DataDir, "chats", chatID+".paused.json"))
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"sessionId":"ses_1"`)
	assert.Empty(t, r.RunningJobs())
}

func TestAPausedChatIsReopenedWithItsSavedInfoAndTheFileGoesWhenItEnds(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	path := filepath.Join(r.DataDir, "chats", chatID+".paused.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path,
		[]byte(`{"path":"/w/chat","sessionId":"ses_1","summary":"so far"}`), 0o600))
	done := runChat(t, r)
	s.waitConns(1)

	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	f.mu.Lock()
	defer f.mu.Unlock()
	require.NotNil(t, f.spec.Reopen)
	assert.Equal(t, "ses_1", f.spec.Reopen.SessionID)
	assert.NoFileExists(t, path)
}

func TestAChatWhoseReopenInfoCannotBeKeptEndsInstead(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	// A file where the directory should be makes the save fail.
	require.NoError(t, os.WriteFile(filepath.Join(r.DataDir, "chats"), nil, 0o600))
	clock := newIdleClock()
	r.Sleep = clock.sleep
	done := runChat(t, r)
	s.waitConns(1)

	close(clock.fire)
	ended := s.waitEnded()
	require.NoError(t, <-done)
	assert.Contains(t, ended[0], "could not be kept")
}

// discards records the worktrees the runner removes.
type discards struct {
	mu    sync.Mutex
	paths []string
	err   error
}

func newDiscards(err error) *discards {
	return &discards{mu: sync.Mutex{}, paths: nil, err: err}
}

func (d *discards) discard(_ context.Context, path string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.paths = append(d.paths, path)
	return d.err
}

func (d *discards) got() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.paths...)
}

func chatWorktree(r *runner.JobRunner) string {
	return filepath.Join(r.DataDir, "chats", "wt")
}

func closedChat(t *testing.T, mutate func(*chatServer, *runner.JobRunner)) (
	*discards, *runner.JobRunner,
) {
	t.Helper()
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	f.left = runner.ChatLeft{
		Branch: "agent/chat-abcd1234", Path: chatWorktree(r), Uncommitted: 1, Unpushed: 0,
	}
	d := newDiscards(nil)
	r.DiscardChat = d.discard
	if mutate != nil {
		mutate(s, r)
	}
	done := runChat(t, r)
	s.waitConns(1)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)
	return d, r
}

func TestClosingAChatRemovesItsWorktreeOnceTheReportIsStored(t *testing.T) {
	var info string
	d, r := closedChat(t, func(_ *chatServer, r *runner.JobRunner) {
		info = filepath.Join(r.DataDir, "chats", chatID+".paused.json")
		require.NoError(t, os.MkdirAll(filepath.Dir(info), 0o700))
		require.NoError(t, os.WriteFile(info, []byte(`{"path":"/w"}`), 0o600))
	})

	assert.Equal(t, []string{chatWorktree(r)}, d.got())
	assert.NoFileExists(t, info)
}

func TestClosingAChatOnATaskKeepsItsWorktree(t *testing.T) {
	d, _ := closedChat(t, func(s *chatServer, _ *runner.JobRunner) { s.keep = true })

	assert.Empty(t, d.got())
}

func TestAChatTheServerDidNotEndKeepsItsWorktreeAndInfo(t *testing.T) {
	var info string
	d, _ := closedChat(t, func(s *chatServer, r *runner.JobRunner) {
		s.endErr = errors.New("server: internal")
		info = filepath.Join(r.DataDir, "chats", chatID+".paused.json")
		require.NoError(t, os.MkdirAll(filepath.Dir(info), 0o700))
		require.NoError(t, os.WriteFile(info, []byte(`{"path":"/w"}`), 0o600))
	})

	assert.Empty(t, d.got())
	assert.FileExists(t, info)
}

func TestAWorktreeOutsideTheChatsDirectoryIsNeverRemoved(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	f.left = runner.ChatLeft{Branch: "b", Path: "/etc", Uncommitted: 1, Unpushed: 0}
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	d := newDiscards(nil)
	r.DiscardChat = d.discard
	done := runChat(t, r)
	s.waitConns(1)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	assert.Empty(t, d.got())
}

func TestAWorktreeThatCannotBeRemovedOnlyLogs(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	f.left = runner.ChatLeft{
		Branch: "b", Path: chatWorktree(r), Uncommitted: 1, Unpushed: 0,
	}
	d := newDiscards(errors.New("busy"))
	r.DiscardChat = d.discard
	done := runChat(t, r)
	s.waitConns(1)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	assert.Equal(t, []string{chatWorktree(r)}, d.got())
}

func pausedInfo(t *testing.T, r *runner.JobRunner, id, path string) string {
	t.Helper()
	info := filepath.Join(r.DataDir, "chats", id+".paused.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(info), 0o700))
	require.NoError(t, os.WriteFile(info, []byte(`{"path":"`+path+`"}`), 0o600))
	return info
}

func TestAPausedChatClosedMeanwhileLosesItsWorktreeInTheSweep(t *testing.T) {
	const other = "dddddddd-2222-3333-4444-555555555555"
	const kept = "eeeeeeee-2222-3333-4444-555555555555"
	const unasked = "ffffffff-2222-3333-4444-555555555555"
	s := newChatServer(t)
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	d := newDiscards(nil)
	r.DiscardChat = d.discard
	gone := pausedInfo(t, r, chatID, chatWorktree(r))
	handedOff := pausedInfo(t, r, kept, filepath.Join(r.DataDir, "chats", "task"))
	open := pausedInfo(t, r, other, filepath.Join(r.DataDir, "chats", "open"))
	s.stoppedChats = map[string]bool{chatID: false, kept: true, unasked: false}

	r.CleanChats(context.Background())

	assert.Equal(t, []string{chatWorktree(r)}, d.got())
	assert.NoFileExists(t, gone)
	assert.NoFileExists(t, handedOff, "the reopen info goes even when the worktree stays")
	assert.FileExists(t, open)
	assert.ElementsMatch(t, []string{chatID, kept, other}, s.asked)
}

func TestTheChatSweepSurvivesAServerThatCannotAnswer(t *testing.T) {
	s := newChatServer(t)
	r := chatRunner(t, s, newFakeChat(),
		runner.OpenCode{Model: "vendor/model", Provider: ""})
	s.listErr = errors.New("server down")
	info := pausedInfo(t, r, chatID, chatWorktree(r))

	r.CleanChats(context.Background())

	assert.FileExists(t, info)
}

// repoless makes the claimed chat one with no repo yet.
func repoless(j *runner.ClaimedJob) {
	j.RepoID, j.RepoOwner, j.RepoName, j.DefaultBranch = "", "", "", ""
}

func TestARepolessChatStartsBoardOnlyAndTakesTheRepoWhenItIsAttached(t *testing.T) {
	s := newChatServer(t)
	repoless(s.job)
	f := newFakeChat()
	f.left = runner.ChatLeft{
		Branch: "agent/chat-abcd1234", Path: "", Uncommitted: 0, Unpushed: 0,
	}
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)

	f.mu.Lock()
	assert.True(t, f.spec.NoRepo)
	assert.Empty(t, f.spec.Token, "there is no repo to clone yet")
	assert.Contains(t, f.spec.Instructions, "no repo yet")
	assert.Contains(t, f.spec.Instructions, "factory_chat_ask")
	require.Len(t, f.spec.MCP, 1, "the owner's MCP servers come along")
	f.mu.Unlock()

	s.say("repo_attached",
		`{"repo_id":"r","owner":"xdoubleu","name":"tools.xdoubleu.com"}`)
	s.say("repo_attached",
		`{"repo_id":"r","owner":"xdoubleu","name":"tools.xdoubleu.com"}`)
	s.say("user_message", "hello")
	require.Eventually(t, func() bool { return len(f.seen()) == 1 },
		5*time.Second, 5*time.Millisecond)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	f.mu.Lock()
	defer f.mu.Unlock()
	assert.Equal(t,
		[]string{"xdoubleu/tools.xdoubleu.com@agent/chat-abcd1234:ghs_clone"},
		f.attached, "cloned once, on the chat's branch, with the new repo's token")
}

func TestARepoThatIsNotAllowedOrBrokenIsNotCloned(t *testing.T) {
	tests := map[string]struct{ payload, want string }{
		"outside the allowlist": {`{"owner":"x","name":"other"}`, "allowlist"},
		"no JSON":               {`nope`, "invalid repo"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := newChatServer(t)
			repoless(s.job)
			f := newFakeChat()
			r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
			done := runChat(t, r)
			s.waitConns(1)

			s.say("repo_attached", tc.payload)
			updates := s.waitUpdates(1)
			s.say("stopped", "")
			s.waitEnded()
			require.NoError(t, <-done)

			assert.Equal(t, "error", updates[0].Events[0].Kind)
			assert.Contains(t, updates[0].Events[0].Payload, tc.want)
			assert.Empty(t, f.attached)
		})
	}
}

func TestAFailedCloneIsReportedAndTheChatCarriesOn(t *testing.T) {
	s := newChatServer(t)
	repoless(s.job)
	f := newFakeChat()
	f.attachErr = errors.New("repository not found")
	f.left = runner.ChatLeft{Branch: "", Path: "", Uncommitted: 0, Unpushed: 0}
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)

	s.say("repo_attached", `{"owner":"xdoubleu","name":"tools.xdoubleu.com"}`)
	updates := s.waitUpdates(1)
	s.say("user_message", "still here")
	require.Eventually(t, func() bool { return len(f.seen()) == 1 },
		5*time.Second, 5*time.Millisecond)
	s.say("stopped", "")
	ended := s.waitEnded()
	require.NoError(t, <-done)

	assert.Contains(t, updates[0].Events[0].Payload, "repository not found")
	assert.Contains(t, ended[0], "no repo", "a session that never got one says so")
}

func TestAChatWithItsRepoIgnoresAReplayedAttach(t *testing.T) {
	s := newChatServer(t)
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)
	s.waitConns(1)

	s.say("repo_attached", `{"owner":"xdoubleu","name":"tools.xdoubleu.com"}`)
	s.say("user_message", "hi")
	require.Eventually(t, func() bool { return len(f.seen()) == 1 },
		5*time.Second, 5*time.Millisecond)
	s.say("stopped", "")
	s.waitEnded()
	require.NoError(t, <-done)

	assert.False(t, f.spec.NoRepo)
	assert.Empty(t, f.attached)
}

func TestARepolessChatWithABranchOutsideAgentIsRefused(t *testing.T) {
	s := newChatServer(t)
	repoless(s.job)
	s.job.Branch = "main"
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	done := runChat(t, r)

	ended := s.waitEnded()
	require.NoError(t, <-done)
	assert.Contains(t, ended[0], "Refused by the runner")
	assert.Zero(t, f.closed)
}

func handedOffChat(
	t *testing.T, commit func(context.Context, string, string) (string, error),
) (string, *discards) {
	t.Helper()
	s := newChatServer(t)
	s.keep = true
	f := newFakeChat()
	r := chatRunner(t, s, f, runner.OpenCode{Model: "vendor/model", Provider: ""})
	f.left = runner.ChatLeft{
		Branch: "agent/chat-abcd1234", Path: chatWorktree(r), Uncommitted: 1, Unpushed: 0,
	}
	d := newDiscards(nil)
	r.DiscardChat = d.discard
	r.CommitChat = commit
	done := runChat(t, r)
	s.waitConns(1)
	s.say("handoff", "")
	s.say("stopped", "")
	ended := s.waitEnded()
	require.NoError(t, <-done)
	return ended[0], d
}

func TestAHandedOffChatCommitsItsLeftoversAndKeepsTheWorktree(t *testing.T) {
	var path, message string
	report, d := handedOffChat(t, func(_ context.Context, p, m string) (string, error) {
		path, message = p, m
		return "abc123", nil
	})

	assert.Contains(t, report,
		"committed to branch agent/chat-abcd1234 at abc123, not pushed")
	assert.Contains(t, path, "wt")
	assert.Contains(t, message, "agent/chat-abcd1234")
	assert.Empty(t, d.got())
}

func TestAHandedOffChatThatCannotCommitSaysSo(t *testing.T) {
	report, _ := handedOffChat(t, func(context.Context, string, string) (string, error) {
		return "", errors.New("disk full")
	})

	assert.Contains(t, report, "could not be committed: disk full")
}

func TestAChatNotHandedOffIsNotCommitted(t *testing.T) {
	_, _ = closedChat(t, func(_ *chatServer, r *runner.JobRunner) {
		r.CommitChat = func(context.Context, string, string) (string, error) {
			t.Error("committed a chat that was not handed off")
			return "", nil
		}
	})
}

func TestAHandedOffChatOnASandboxWithoutSessionsSaysItCouldNotCommit(t *testing.T) {
	report, _ := handedOffChat(t, nil)

	assert.Contains(t, report, "could not be committed")
}
