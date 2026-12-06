package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	wk "tools.xdoubleu.com/wardkeep/runner"
)

const (
	// chatFlushEvery is how often the harness's events reach the server mid-turn.
	chatFlushEvery = 200 * time.Millisecond
	// chatCancelWait is how long a stopped chat's turn gets to end after Cancel
	// before the VM is destroyed under it.
	chatCancelWait = 10 * time.Second
	// chatGiveUp is how long the chat survives with no socket to the server.
	chatGiveUp = 10 * time.Minute
	chatQueue  = 64
	// chatIdle is how long a chat with no turn running and no message waits
	// before it is paused.
	chatIdle  = 30 * time.Minute
	closeWait = 2 * time.Minute

	eventUpdate     = "update"
	eventPermission = "permission"
	eventError      = "error"
	eventLimited    = "limited"
	eventSwitch     = "switch"
	stateIdle       = "idle"
	statePaused     = "paused"
)

// chatInstructions is the chat's system prompt, sent ahead of the first message:
// ACP has no system prompt of its own, and OpenCode's own question tool may not
// reach the person.
const chatInstructions = "You are in a chat with a person through the factory. " +
	"When you need them to choose between options or to confirm something, call " +
	"the factory_chat_ask tool (a question, 2 to 4 options, multi_select when " +
	"several may be chosen) instead of asking in prose or with another question " +
	"tool: it shows them a card and returns their answer. When it returns status " +
	"waiting, call it again with the same ask_id until it returns the answer."

// boardOnlyInstructions are added while a chat has no repo: it works on the board
// alone, and the scratch directory is not a place to keep anything.
const boardOnlyInstructions = "\n\nThis chat has no repo yet. Work only through the " +
	"board tools: read the board and file or update tasks. Write no code and no " +
	"files, and leave nothing behind. When a repo is attached you will be told."

// repoAttachedNote tells the harness a repo arrived; the chat is a repo chat from
// then on.
const repoAttachedNote = "A repo was attached to this chat and cloned into /work on " +
	"branch %s (%s/%s). It is now a repo chat: you may read and change its code, " +
	"and the earlier restriction to the board no longer applies."

// ChatSession is the harness session of one chat, wardcase's session.Chat in
// production.
type ChatSession interface {
	// Prompt runs one turn to its end and returns why it stopped.
	Prompt(ctx context.Context, text string) (string, error)
	// Cancel asks the turn in progress to stop.
	Cancel() error
	// Switch continues the chat on another harness in the same worktree, seeded
	// with a summary of the conversation; model is the OpenCode model, or empty.
	Switch(ctx context.Context, harness, model string) error
	// AttachRepo clones the repo into the session's empty /work on branch, with the
	// host's token, and goes on in the same session. The chat has no repo before.
	AttachRepo(ctx context.Context, owner, name, branch, token string) error
	// Pause destroys the VM and harness but keeps the worktree, and returns what
	// Reopen needs. The session is unusable afterwards.
	Pause(ctx context.Context) PausedChat
	// Close ends the session and its VM, and says what the worktree was left with.
	Close(ctx context.Context) ChatLeft
}

// PausedChat is what reopens a paused chat, kept on disk across runner restarts.
type PausedChat struct {
	Path      string `json:"path"`
	Branch    string `json:"branch"`
	Harness   string `json:"harness"`
	SessionID string `json:"sessionId"`
	Summary   string `json:"summary"`
}

// pausedPath is where a chat's reopen info lives; the chat id is a UUID.
func (r *JobRunner) pausedPath(chatID string) string {
	return filepath.Join(r.DataDir, "chats", chatID+".paused.json")
}

// loadPaused reads the reopen info of a paused chat, nil when it has none.
func (r *JobRunner) loadPaused(chatID string) *PausedChat {
	raw, err := os.ReadFile(r.pausedPath(chatID))
	if err != nil {
		return nil
	}
	var p PausedChat
	if json.Unmarshal(raw, &p) != nil || p.Path == "" {
		return nil
	}
	return &p
}

func (r *JobRunner) savePaused(chatID string, p PausedChat) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode the paused chat: %w", err)
	}
	path := r.pausedPath(chatID)
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create the chats directory: %w", err)
	}
	if err = os.WriteFile(path, raw, statusPerm); err != nil {
		return fmt.Errorf("save the paused chat: %w", err)
	}
	return nil
}

// pausedWorktree is the worktree a paused chat kept, "" when it has none.
func (r *JobRunner) pausedWorktree(chatID string) string {
	if p := r.loadPaused(chatID); p != nil {
		return p.Path
	}
	return ""
}

// dropChat forgets a closed chat: its reopen info goes, and so does its worktree
// unless the server keeps it for the chat's task. Only a worktree under the
// runner's own chats directory is removed.
func (r *JobRunner) dropChat(ctx context.Context, chatID, worktree string, keep bool) {
	_ = os.Remove(r.pausedPath(chatID))
	if keep || worktree == "" {
		return
	}
	root := filepath.Join(r.DataDir, "chats")
	if rel, err := filepath.Rel(root, worktree); err != nil || !filepath.IsLocal(rel) {
		r.Log.Warn("not removing a worktree outside the chats directory",
			"chat", chatID, "path", worktree)
		return
	}
	discard := r.DiscardChat
	if discard == nil {
		discard = r.discardWardcase
	}
	if err := discard(ctx, worktree); err != nil {
		r.Log.Warn("could not remove the chat's worktree",
			"chat", chatID, "path", worktree, "error", err)
	}
}

// CleanChats removes the reopen info and worktrees of paused chats that were
// closed meanwhile, which only the server knows. The server is untrusted, so it
// can only name chats the runner asked about. A failure is only logged; the next
// sweep tries again.
func (r *JobRunner) CleanChats(ctx context.Context) {
	api, ok := r.API.(ChatAPI)
	if !ok {
		return
	}
	ids := r.pausedChats()
	for len(ids) > 0 {
		batch := ids[:min(len(ids), wk.MaxSessionQuery)]
		ids = ids[len(batch):]
		stopped, err := api.ListStoppedChats(ctx, r.Token, batch)
		if err != nil {
			if ctx.Err() == nil {
				r.Log.Warn("could not ask which chats are closed", "error", err)
			}
			return
		}
		for _, c := range stopped {
			if !slices.Contains(batch, c.ChatID) {
				continue
			}
			r.dropChat(ctx, c.ChatID, r.pausedWorktree(c.ChatID), c.KeepWorktree)
		}
	}
}

// pausedChats are the ids of the chats that have reopen info on disk.
func (r *JobRunner) pausedChats() []string {
	entries, err := os.ReadDir(filepath.Join(r.DataDir, "chats"))
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		if id, found := strings.CutSuffix(e.Name(), ".paused.json"); found &&
			jobIDPattern.MatchString(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// ChatLeft is what a closed session left in its worktree.
type ChatLeft struct {
	Branch string
	// Path is the worktree, empty once nothing was left and it was removed.
	Path        string
	Uncommitted int
	Unpushed    int
}

// ChatSpec is what a chat's session is opened with.
type ChatSpec struct {
	Job *ClaimedJob
	// Token clones the repo, for the host's git only; empty uses the host's own
	// credentials.
	Token string
	// Model is the OpenRouter model of the OpenCode harness.
	Model string
	// MCP are the device's MCP servers the session gets beside the board.
	MCP []MCPServer
	// Order is the harnesses to offer at a usage limit, in turn after the one the
	// chat runs on.
	Order []string
	// Reopen continues a paused chat in its kept worktree; nil starts a new one.
	Reopen *PausedChat
	// Instructions go to the harness ahead of the first message.
	Instructions string
	// NoRepo starts a new chat in an empty directory with no repo.
	NoRepo bool
	// OnEvent receives what the harness reports, one at a time, in order: kind is
	// "update" or "permission", payload JSON.
	OnEvent func(kind, payload string)
}

// ChatOpener opens a chat's harness session.
type ChatOpener func(ctx context.Context, spec ChatSpec) (ChatSession, error)

// checkChat refuses a chat the runner's own rules don't allow, whatever the server
// says: its ids must be UUIDs, the repo and branch inside the allowlist, and this
// Mac must run a harness with a chat mode.
func (r *JobRunner) checkChat(job *ClaimedJob) error {
	if !jobIDPattern.MatchString(job.ID) || !jobIDPattern.MatchString(job.ChatID) {
		return fmt.Errorf("%w: invalid chat id", ErrRefused)
	}
	if r.Mode != nil && r.Mode() == ModeOff {
		return fmt.Errorf("%w: this Mac's mode is off", ErrRefused)
	}
	if _, ok := r.harnessFor(job).(OpenCode); !ok {
		return fmt.Errorf("%w: this Mac runs Claude Code, which has no chat mode", ErrRefused)
	}
	if job.RepoOwner == "" && job.RepoName == "" {
		// A chat with no repo yet; the repo is checked when one is attached.
		return checkChatBranch(job.Branch)
	}
	allowed, err := r.Allowed()
	if err != nil {
		return fmt.Errorf("read the repo allowlist: %w", err)
	}
	return Validate(Job{
		Repo:       job.RepoOwner + "/" + job.RepoName,
		Branch:     job.Branch,
		BaseBranch: job.DefaultBranch,
	}, allowed)
}

func checkChatBranch(branch string) error {
	if !strings.HasPrefix(branch, BranchPrefix) || !wk.ValidRef(branch) {
		return fmt.Errorf("%w: branch %q is outside %s*", ErrRefused, branch, BranchPrefix)
	}
	return nil
}

// runChat bridges a claimed chat to a harness session until the person stops it,
// the server drops it or the runner shuts down, then reports what it left. The
// chat job holds its slot meanwhile; the server finishes it when the chat stops.
func (r *JobRunner) runChat(ctx context.Context, job *ClaimedJob) {
	api, ok := r.API.(ChatAPI)
	if !ok {
		r.Log.Error("the server client cannot run chats", "chat", job.ChatID)
		return
	}
	secrets := append(r.secrets(), r.chatSecrets(job)...)
	// end closes the chat on the server, then removes its worktree (and the reopen
	// info) unless the chat belongs to a task. A close the server did not take
	// keeps both, for the stopped-chat sweep.
	end := func(report, worktree string) {
		// Told even when the runner is shutting down: the server would otherwise
		// wait five minutes to call the chat lost.
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), completeTimeout)
		defer cancel()
		report = redact(report, redactions(secrets))
		keep, err := api.EndChat(done, r.Token, job.ChatID, report)
		if err != nil {
			r.Log.Warn("could not end the chat", "chat", job.ChatID, "error", err)
			return
		}
		r.dropChat(done, job.ChatID, worktree, keep)
	}
	if err := r.checkChat(job); err != nil {
		end("Refused by the runner: "+err.Error(), r.pausedWorktree(job.ChatID))
		return
	}
	if err := r.checkCredential(); err != nil {
		end("The chat could not start: "+err.Error(), r.pausedWorktree(job.ChatID))
		return
	}
	r.Log.Info("chat claimed", "chat", job.ChatID, "repo", job.RepoOwner+"/"+job.RepoName)
	kept := r.loadPaused(job.ChatID)

	b := &chatBridge{
		r: r, api: api, job: job, redactions: redactions(secrets),
		sleep: r.sleeper(), sess: nil, mu: sync.Mutex{}, pending: nil,
		flushMu: sync.Mutex{}, worktree: "", handOff: false,
		// A paused chat that never got a repo still needs its clone.
		attached: job.RepoOwner != "" && (kept == nil || kept.Branch != ""),
	}
	sess, err := r.openChat(ctx, job, b.onEvent)
	if err != nil {
		end("The chat could not start: "+err.Error(), r.pausedWorktree(job.ChatID))
		return
	}
	b.sess = sess
	report, paused := b.run(ctx)
	if paused {
		return
	}
	end(report, b.worktree)
}

// chatSecrets are the values a chat's transcript must not carry: the job's board
// account, which the egress proxy holds for the VM.
func (*JobRunner) chatSecrets(job *ClaimedJob) []string {
	return []string{job.MCPClientSecret}
}

func (r *JobRunner) sleeper() func(context.Context, time.Duration) {
	if r.Sleep != nil {
		return r.Sleep
	}
	return sleepCtx
}

func (r *JobRunner) openChat(
	ctx context.Context,
	job *ClaimedJob,
	onEvent func(kind, payload string),
) (ChatSession, error) {
	harness := r.harnessFor(job)
	spec := ChatSpec{
		Job: job, Token: "", Model: "", MCP: nil, Order: chatOrder(harness, r.ChatOrder),
		Instructions: chatInstructions, NoRepo: job.RepoOwner == "", OnEvent: onEvent,
		Reopen: r.loadPaused(job.ChatID),
	}
	if spec.Reopen != nil && spec.Reopen.Branch == "" {
		spec.NoRepo = true
	}
	if spec.NoRepo {
		spec.Instructions += boardOnlyInstructions
	}
	if oc, ok := harness.(OpenCode); ok {
		spec.Model = oc.Model
	}
	// The token is the host's: wardcase clones with it and it never enters the VM.
	if job.RepoOwner != "" {
		token, err := r.API.GetPushToken(ctx, r.Token, job.ID)
		if err != nil && !PushUnavailable(err) {
			return nil, fmt.Errorf("get the clone token: %w", err)
		}
		spec.Token = token
	}
	if r.MCP != nil {
		servers, missing, mcpErr := r.MCP()
		if mcpErr != nil {
			return nil, fmt.Errorf("read the device's MCP servers: %w", mcpErr)
		}
		if len(missing) > 0 {
			r.Log.Warn("MCP servers not signed in", "servers", strings.Join(missing, ", "))
		}
		spec.MCP = servers
	}
	open := r.OpenChat
	if open == nil {
		open = r.openWardcaseChat
	}
	return open(ctx, spec)
}

// chatBridge carries one chat: the person's messages in, the harness's events out.
type chatBridge struct {
	r          *JobRunner
	api        ChatAPI
	job        *ClaimedJob
	sess       ChatSession
	redactions []string
	sleep      func(context.Context, time.Duration)

	mu      sync.Mutex
	pending []ChatEvent
	// flushMu keeps a batch's writes in the order the events came.
	flushMu sync.Mutex
	// worktree is what the closed session left on disk, "" when nothing.
	worktree string
	// attached is whether the chat has its repo; only the work goroutine moves it.
	attached bool
	// handOff is whether the person handed the chat off as a task; only run's
	// loop sets it, before finish reads it.
	handOff bool
}

// onEvent queues one harness event for the server.
func (b *chatBridge) onEvent(kind, payload string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = append(b.pending, ChatEvent{
		Kind: kind, Payload: redact(payload, b.redactions),
	})
}

// take empties the queue.
func (b *chatBridge) take() []ChatEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.pending
	b.pending = nil
	return out
}

// flush sends the queued events, and state when it is not empty, in order. A
// batch that cannot be sent is lost only when ctx ends.
func (b *chatBridge) flush(ctx context.Context, link *chatLink, state string) error {
	b.flushMu.Lock()
	defer b.flushMu.Unlock()
	events := b.take()
	for len(events) > maxEventsPerBatch {
		if err := link.write(ctx, ChatUpdate{
			State: "", Events: events[:maxEventsPerBatch],
		}); err != nil {
			return err
		}
		events = events[maxEventsPerBatch:]
	}
	if len(events) == 0 && state == "" {
		return nil
	}
	return link.write(ctx, ChatUpdate{State: state, Events: events})
}

// run is the chat's life: it returns the report once the chat ended, or paused
// when it went idle and was paused instead, which has no report.
func (b *chatBridge) run(ctx context.Context) (string, bool) {
	bridgeCtx, stop := context.WithCancel(ctx)
	defer stop()
	link := newChatLink(b.api, b.r.Token, b.job.ChatID, b.sleep, b.r.Log)
	inbox := make(chan ChatFrame, chatQueue)
	linkDone := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Go(func() { linkDone <- link.pump(bridgeCtx, inbox) })

	stopped := make(chan struct{}, 1)
	wg.Go(func() { b.checkIns(bridgeCtx, stopped) })
	wg.Go(func() { b.flushLoop(bridgeCtx, link) })

	var (
		turn  chan struct{}
		queue []chatWork
		why   string
	)
	idle := newIdleTimer(bridgeCtx, b.sleep)
	defer idle.stop()
	paused := false
loop:
	for {
		select {
		case f := <-inbox:
			idle.reset()
			switch f.Kind {
			case frameHandOff:
				b.handOff = true
			case frameStopped:
				break loop
			case frameMessage, frameAnswer:
				queue = append(queue, chatWork{text: f.Payload, switchTo: nil, attach: nil})
			case frameSwitch:
				queue = append(queue,
					chatWork{text: "", switchTo: parseSwitch(f.Payload), attach: nil})
			case frameRepoAttached:
				queue = append(queue,
					chatWork{text: "", switchTo: nil, attach: parseAttach(f.Payload)})
			}
		case <-turn:
			turn = nil
			idle.reset()
		case g := <-idle.fired:
			if idle.due(g, turn, len(queue)) {
				paused = true
				break loop
			}
		case err := <-linkDone:
			why = "the server connection was lost for good: " + err.Error()
			if ChatGone(err) {
				why = "the server no longer lists this chat for this runner"
			}
			break loop
		case <-stopped:
			break loop
		case <-ctx.Done():
			why = "the runner shut down"
			break loop
		}
		if turn == nil && len(queue) > 0 {
			turn = b.startWork(bridgeCtx, link, queue[0])
			queue = queue[1:]
		}
	}

	return b.finish(ctx, link, turn, paused, why, stop, &wg)
}

// finish ends the loop's chat: paused when it went idle, else closed with a report.
func (b *chatBridge) finish(
	ctx context.Context,
	link *chatLink,
	turn chan struct{},
	paused bool,
	why string,
	stop context.CancelFunc,
	wg *sync.WaitGroup,
) (string, bool) {
	if paused {
		if b.pause(ctx, link, stop, wg) {
			return "", true
		}
		why = "the idle chat could not be kept for later"
	}
	if turn != nil {
		_ = b.sess.Cancel()
		select {
		case <-turn:
		case <-time.After(chatCancelWait):
		}
	}
	// The events the last turn left go out while the server still takes them.
	flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), completeTimeout)
	_ = b.flush(flushCtx, link, "")
	cancel()
	stop()
	wg.Wait()
	closeCtx, cancelClose := context.WithTimeout(context.WithoutCancel(ctx), closeWait)
	defer cancelClose()
	left := b.sess.Close(closeCtx)
	b.worktree = left.Path
	report := chatReport(left, why)
	if b.handOff && left.Path != "" {
		report += " " + b.commitLeft(closeCtx, left)
	}
	return report, false
}

// commitLeft commits what a handed-off chat left to its branch, which stays on
// this Mac, and says what came of it.
func (b *chatBridge) commitLeft(ctx context.Context, left ChatLeft) string {
	commit := b.r.CommitChat
	if commit == nil {
		commit = b.r.commitWardcase
	}
	sha, err := commit(ctx, left.Path, "Chat hand-off on "+left.Branch)
	if err != nil {
		b.r.Log.Warn("could not commit the handed-off chat",
			"chat", b.job.ChatID, "error", err)
		return "Handed off, but the changes could not be committed: " + err.Error() + "."
	}
	return fmt.Sprintf("Handed off: committed to branch %s at %s, not pushed.",
		left.Branch, sha)
}

// pause keeps an idle chat's worktree and tells the server it is paused, which
// finishes the chat's job. It reports false, with the chat ended instead, when
// the reopen info could not be kept.
func (b *chatBridge) pause(
	ctx context.Context,
	link *chatLink,
	stop context.CancelFunc,
	wg *sync.WaitGroup,
) bool {
	closeCtx, cancelClose := context.WithTimeout(context.WithoutCancel(ctx), closeWait)
	defer cancelClose()
	p := b.sess.Pause(closeCtx)
	if err := b.r.savePaused(b.job.ChatID, p); err != nil {
		b.r.Log.Error("could not keep the paused chat", "chat", b.job.ChatID, "error", err)
		return false
	}
	flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), completeTimeout)
	defer cancel()
	if err := b.flush(flushCtx, link, statePaused); err != nil {
		b.r.Log.Warn("could not report the pause", "chat", b.job.ChatID, "error", err)
	}
	stop()
	wg.Wait()
	return true
}

// chatWork is one thing the chat does in turn: prompt the harness, or move to
// another one.
type chatWork struct {
	text     string
	switchTo *switchRequest
	attach   *attachRequest
}

// attachRequest is a repo_attached frame's payload.
type attachRequest struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

// parseAttach reads a repo_attached payload; one that is not JSON names no repo,
// which the attach then refuses.
func parseAttach(payload string) *attachRequest {
	var req attachRequest
	_ = json.Unmarshal([]byte(payload), &req)
	return &req
}

// attachRepo clones the repo the board attached into the chat. The server is
// untrusted: the repo must be one this Mac allows, and a repeat of an attach the
// chat already took (a replay) does nothing.
func (b *chatBridge) attachRepo(ctx context.Context, req *attachRequest) error {
	if b.attached {
		return nil
	}
	repo := req.Owner + "/" + req.Name
	if !ValidRepo(repo) {
		return fmt.Errorf("%w: invalid repo %q", ErrRefused, repo)
	}
	allowed, err := b.r.Allowed()
	if err != nil {
		return fmt.Errorf("read the repo allowlist: %w", err)
	}
	if !wk.AllowedRepo(repo, allowed) {
		return fmt.Errorf("%w: repo %q is not in the allowlist", ErrRefused, repo)
	}
	// The board gave the job its repo with the attach, so its token is the repo's.
	token, err := b.r.API.GetPushToken(ctx, b.r.Token, b.job.ID)
	if err != nil && !PushUnavailable(err) {
		return fmt.Errorf("get the clone token: %w", err)
	}
	if err = b.sess.AttachRepo(ctx, req.Owner, req.Name, b.job.Branch, token); err != nil {
		return fmt.Errorf("clone %s: %w", repo, err)
	}
	b.attached = true
	return nil
}

// switchRequest is a switch_request frame's payload.
type switchRequest struct {
	Harness string `json:"harness"`
	Model   string `json:"model"`
}

// parseSwitch reads a switch_request payload; one that is not JSON asks for
// nothing, which the switch then reports.
func parseSwitch(payload string) *switchRequest {
	var req switchRequest
	_ = json.Unmarshal([]byte(payload), &req)
	return &req
}

// startWork runs the work in the background, so the person's stop is still heard
// while it runs, and returns a channel closed when it ended.
func (b *chatBridge) startWork(
	ctx context.Context,
	link *chatLink,
	work chatWork,
) chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		var err error
		switch {
		case work.switchTo != nil:
			err = b.sess.Switch(ctx, work.switchTo.Harness, work.switchTo.Model)
		case work.attach != nil:
			err = b.attachRepo(ctx, work.attach)
		default:
			_, err = b.sess.Prompt(ctx, work.text)
		}
		if err != nil && ctx.Err() == nil {
			b.onEvent(eventError, err.Error())
		}
		if ferr := b.flush(ctx, link, stateIdle); ferr != nil && ctx.Err() == nil {
			b.r.Log.Warn("could not report the turn", "chat", b.job.ChatID, "error", ferr)
		}
	}()
	return done
}

// flushLoop forwards the events of a turn while it runs.
func (b *chatBridge) flushLoop(ctx context.Context, link *chatLink) {
	t := time.NewTicker(chatFlushEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			_ = b.flush(ctx, link, "")
		case <-ctx.Done():
			return
		}
	}
}

// checkIns reports the chat's job alive, and signals stopped when the server says
// the job is over: the chat was stopped or lost.
func (b *chatBridge) checkIns(ctx context.Context, stopped chan<- struct{}) {
	every := b.r.CheckInEvery
	if every <= 0 {
		every = CheckInEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			stop, err := b.r.API.CheckIn(ctx, b.r.Token, b.job.ID, "")
			if err != nil {
				b.r.Log.Debug("chat check-in failed", "chat", b.job.ChatID, "error", err)
				continue
			}
			if stop {
				select {
				case stopped <- struct{}{}:
				default:
				}
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// chatReport says what the session left behind; why, when set, is why the runner
// ended a chat the person did not stop.
func chatReport(left ChatLeft, why string) string {
	var parts []string
	if why != "" {
		parts = append(parts, "The runner ended the chat: "+why+".")
	}
	switch {
	case left.Branch == "":
		parts = append(parts, "The chat had no repo; nothing was left.")
	case left.Uncommitted == 0 && left.Unpushed == 0:
		parts = append(parts, "Nothing was left on branch "+left.Branch+".")
	default:
		parts = append(parts, fmt.Sprintf(
			"Branch %s was left with %d uncommitted file(s) and %d unpushed commit(s) in %s.",
			left.Branch, left.Uncommitted, left.Unpushed, left.Path))
	}
	return strings.Join(parts, " ")
}

// chatLink is a chat's socket to the server. It redials with the last seq it saw,
// and hands writers the live connection, waiting while there is none.
type chatLink struct {
	api     ChatAPI
	token   string
	chatID  string
	sleep   func(context.Context, time.Duration)
	log     *slog.Logger
	now     func() time.Time
	mu      sync.Mutex
	conn    ChatConn
	changed chan struct{}
	cursor  int
}

func newChatLink(
	api ChatAPI,
	token, chatID string,
	sleep func(context.Context, time.Duration),
	log *slog.Logger,
) *chatLink {
	return &chatLink{
		api: api, token: token, chatID: chatID, sleep: sleep, log: log,
		now: time.Now, mu: sync.Mutex{}, conn: nil, changed: make(chan struct{}),
		cursor: 0,
	}
}

func (l *chatLink) state() (ChatConn, <-chan struct{}, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.conn, l.changed, l.cursor
}

func (l *chatLink) setConn(c ChatConn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.conn = c
	close(l.changed)
	l.changed = make(chan struct{})
}

// drop forgets c when it is still the live connection.
func (l *chatLink) drop(c ChatConn) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn == c {
		l.conn = nil
	}
}

// fresh reports whether seq is past the cursor, and moves the cursor there: the
// server may repeat what a replay just sent.
func (l *chatLink) fresh(seq int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if seq <= l.cursor {
		return false
	}
	l.cursor = seq
	return true
}

// write sends the update on the live connection, waiting for the next one when it
// fails, until ctx ends.
func (l *chatLink) write(ctx context.Context, u ChatUpdate) error {
	for {
		conn, changed, _ := l.state()
		if conn != nil {
			err := conn.Write(ctx, u)
			if err == nil {
				return nil
			}
			l.drop(conn)
			conn.Close()
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return fmt.Errorf("send the chat update: %w", ctx.Err())
		}
	}
}

// pump keeps a socket open and forwards the person's messages to inbox, each
// once, in order. It returns when ctx ends, the server refuses the runner for
// good, or it has had no socket for chatGiveUp.
func (l *chatLink) pump(ctx context.Context, inbox chan<- ChatFrame) error {
	backoff := minLoop
	downSince := l.now()
	for ctx.Err() == nil {
		_, _, after := l.state()
		conn, err := l.api.DialChat(ctx, l.token, l.chatID, after)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			if ChatGone(err) {
				return err
			}
			if l.now().Sub(downSince) > chatGiveUp {
				return fmt.Errorf("no connection for %s: %w", chatGiveUp, err)
			}
			l.log.Warn("the chat socket failed; retrying", "chat", l.chatID,
				"error", err, "retry_in", backoff)
			l.sleep(ctx, backoff)
			backoff = min(backoff*backoffFactor, maxBackoff)
			continue
		}
		backoff = minLoop
		l.setConn(conn)
		l.read(ctx, conn, inbox)
		l.drop(conn)
		conn.Close()
		downSince = l.now()
	}
	return ctx.Err() //nolint:wrapcheck // the caller reads it as the end
}

// read forwards frames until the connection fails.
func (l *chatLink) read(ctx context.Context, conn ChatConn, inbox chan<- ChatFrame) {
	for {
		f, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if f.Kind == "" || f.Kind == frameState || (f.Seq > 0 && !l.fresh(f.Seq)) {
			continue
		}
		select {
		case inbox <- f:
		case <-ctx.Done():
			return
		}
	}
}

// idleTimer fires chatIdle after its last reset, on the bridge's sleeper.
type idleTimer struct {
	ctx    context.Context
	sleep  func(context.Context, time.Duration)
	fired  chan int
	gen    int
	cancel context.CancelFunc
}

func newIdleTimer(
	ctx context.Context,
	sleep func(context.Context, time.Duration),
) *idleTimer {
	t := &idleTimer{
		ctx: ctx, sleep: sleep, fired: make(chan int, 1), gen: 0, cancel: func() {},
	}
	t.reset()
	return t
}

// reset restarts the wait; a firing from before it is no longer current.
func (t *idleTimer) reset() {
	t.cancel()
	t.gen++
	gen := t.gen
	ctx, cancel := context.WithCancel(t.ctx)
	t.cancel = cancel
	go func() {
		t.sleep(ctx, chatIdle)
		if ctx.Err() == nil {
			select {
			case t.fired <- gen:
			default:
			}
		}
	}()
}

// due reports whether a firing is the latest and nothing is running or waiting.
func (t *idleTimer) due(gen int, turn chan struct{}, queued int) bool {
	return gen == t.gen && turn == nil && queued == 0
}

func (t *idleTimer) stop() { t.cancel() }
