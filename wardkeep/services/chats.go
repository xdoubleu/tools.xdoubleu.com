package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/storage"
)

const (
	maxChatMessageLen = 20000
	maxChatReportLen  = 20000
	maxChatBatch      = 200
	// maxHandOffReport is how much of a chat's report a hand-off puts in a task.
	maxHandOffReport = 4000
	// DefaultChatEvents and MaxChatEvents bound one replay.
	DefaultChatEvents = 200
	MaxChatEvents     = 500
	// MaxChatSessions is the most sessions one list returns.
	MaxChatSessions = 100
	// ChatEventsKeptFor is how long a closed chat keeps its events.
	ChatEventsKeptFor = 30 * 24 * time.Hour
)

// ChatService runs chat sessions: a person talking to a harness on one runner.
type ChatService struct {
	chats   ChatStore
	repos   RepoStore
	tasks   TaskStore
	runners RunnerStore
	// accounts is nil when jobs get no agent account of their own.
	accounts JobAccounts
	now      func() time.Time
	// askPoll is how often a waiting chat_ask looks for the answer.
	askPoll time.Duration
}

// StartChat is what a new session needs; RepoID and TaskID are uuid.Nil for none,
// and a task needs its repo.
type StartChat struct {
	RepoID   uuid.UUID
	TaskID   uuid.UUID
	Harness  models.Harness
	RunnerID uuid.UUID
}

// requireChatActor limits chats to a human admin in a browser: a session is a
// shell on the runner's Mac, so it is as privileged as running a task.
func requireChatActor(actor models.Actor) error {
	if !actor.IsBrowserAdmin() {
		return forbidden("only a human admin in a browser session can use chat")
	}
	return nil
}

// Start opens a session pinned to the runner. The runner must be online and have
// a free job slot, which the session then holds until it stops.
func (s *ChatService) Start(
	ctx context.Context,
	actor models.Actor,
	in StartChat,
) (*models.ChatSession, error) {
	if err := requireChatActor(actor); err != nil {
		return nil, err
	}
	if !in.Harness.Valid() {
		return nil, badRequest("invalid harness")
	}
	repoID := uuid.Nil
	if in.RepoID != uuid.Nil {
		repo, repoErr := s.repos.Get(ctx, in.RepoID)
		if repoErr != nil {
			return nil, repoErr
		}
		repoID = repo.ID
	}
	branch := "agent/chat-" + uuid.NewString()[:8]
	var task *models.Task
	var comments []models.Comment
	if in.TaskID != uuid.Nil {
		if repoID == uuid.Nil {
			return nil, badRequest("a task needs its repo")
		}
		var taskErr error
		task, taskErr = s.tasks.Get(ctx, in.TaskID)
		if taskErr != nil {
			return nil, taskErr
		}
		if comments, taskErr = s.tasks.Comments(ctx, in.TaskID); taskErr != nil {
			return nil, taskErr
		}
		if task.RepoID != repoID {
			return nil, badRequest("the task belongs to another repo")
		}
		branch = branchFor(task)
	}
	if err := s.requireOnline(ctx, in.RunnerID); err != nil {
		return nil, err
	}

	session, err := s.chats.Start(ctx, models.ChatSession{
		ID: uuid.Nil, RepoID: repoID, TaskID: in.TaskID, Harness: in.Harness,
		RunnerID: in.RunnerID, JobID: uuid.Nil, State: "", Branch: branch,
		Report: "", LastMessage: "", NextHarness: "", LimitResets: nil,
		LastSeq: 0, HandOffTaskID: uuid.Nil, CreatedBy: "", CreatedAt: time.Time{},
		UpdatedAt: time.Time{}, StoppedAt: nil,
	}, actor.String())
	if errors.Is(err, storage.ErrConflict) {
		return nil, conflict("the runner is already running as many jobs as it allows")
	}
	if err != nil || task == nil {
		return session, err
	}
	// The chat stays usable without its context, so a failed seed is not an error.
	if seedErr := s.reply(ctx, actor, session.ID, taskContext(task, comments),
		[]models.ChatState{models.ChatIdle}, models.ChatEventMessage); seedErr == nil {
		session.State = models.ChatWorking
	}
	return session, nil
}

// taskContext is the first message of a chat about a task: what the board holds
// of it, cut to fit a message.
func taskContext(task *models.Task, comments []models.Comment) string {
	var b strings.Builder
	b.WriteString("This chat is about task " + models.TaskRef(task.Number) +
		": " + task.Title + "\n\n")
	if body := strings.TrimSpace(task.Body); body != "" {
		b.WriteString(body + "\n\n")
	}
	for _, c := range comments {
		b.WriteString("Comment by " + c.Author + ":\n" + c.Body + "\n\n")
	}
	b.WriteString("Read this as context and wait for my instructions.")
	return clipRunes(b.String(), maxChatMessageLen)
}

// AttachRepo gives an open chat that has no repo its repo, and tells the runner
// and the web with a repo_attached event naming it.
func (s *ChatService) AttachRepo(
	ctx context.Context,
	actor models.Actor,
	id, repoID uuid.UUID,
) (*models.ChatSession, error) {
	if err := requireChatActor(actor); err != nil {
		return nil, err
	}
	repo, err := s.repos.Get(ctx, repoID)
	if err != nil {
		return nil, err
	}
	// Not found stays distinct from a session that cannot take a repo.
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if session.State == models.ChatStopped {
		return nil, conflict("the session has already stopped")
	}
	if session.RepoID != uuid.Nil {
		return nil, conflict("the session already has a repo")
	}
	payload, err := json.Marshal(map[string]string{
		"repo_id": repo.ID.String(), "owner": repo.Owner, "name": repo.Name,
	})
	if err != nil {
		return nil, err
	}
	session, err = s.chats.AttachRepo(ctx, id, repo.ID, models.ChatEventInput{
		Kind: models.ChatEventRepoAttached, Payload: string(payload),
	})
	if errors.Is(err, storage.ErrConflict) {
		return nil, conflict("the session is closed or already has a repo")
	}
	return session, err
}

func (s *ChatService) requireOnline(ctx context.Context, runnerID uuid.UUID) error {
	runners, err := s.runners.List(ctx)
	if err != nil {
		return err
	}
	for i := range runners {
		if runners[i].ID == runnerID {
			if !runners[i].Online(s.now()) {
				return conflict("the runner is offline")
			}
			return nil
		}
	}
	return storage.ErrNotFound
}

// Get returns one session.
func (s *ChatService) Get(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
) (*models.ChatSession, error) {
	if err := requireChatActor(actor); err != nil {
		return nil, err
	}
	return s.chats.Get(ctx, id)
}

// List returns the newest sessions first, without the stopped ones when
// activeOnly.
func (s *ChatService) List(
	ctx context.Context,
	actor models.Actor,
	activeOnly bool,
) ([]models.ChatSession, error) {
	if err := requireChatActor(actor); err != nil {
		return nil, err
	}
	return s.chats.List(ctx, activeOnly, MaxChatSessions)
}

// SendMessage hands the harness a message while it waits for one. A paused chat
// takes it too: the chat starts its runner's VM again in the same worktree.
func (s *ChatService) SendMessage(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	text string,
) error {
	if err := requireChatActor(actor); err != nil {
		return err
	}
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return err
	}
	if session.State == models.ChatPaused {
		return s.resume(ctx, actor, id, text)
	}
	return s.reply(ctx, actor, id, text,
		[]models.ChatState{models.ChatIdle, models.ChatLimited}, models.ChatEventMessage)
}

// SwitchChat is a person's request to continue a limited chat on another harness
// (and model). The runner reads it like a message and answers with a switch
// event, which puts the chat back to work.
func (s *ChatService) SwitchChat(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	harness models.Harness,
	model string,
) error {
	if err := requireChatActor(actor); err != nil {
		return err
	}
	if !harness.Valid() {
		return badRequest("invalid harness")
	}
	model = strings.TrimSpace(model)
	if utf8.RuneCountInString(model) > maxKindLen {
		return badRequest("the model is too long")
	}
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return err
	}
	if session.State != models.ChatLimited {
		return conflict("the session has not hit a usage limit")
	}
	payload, err := json.Marshal(map[string]string{
		"harness": string(harness), "model": model,
	})
	if err != nil {
		return err
	}
	return stoppedIsConflict(s.chats.Append(ctx, id, []models.ChatEventInput{
		{Kind: models.ChatEventSwitchRequest, Payload: string(payload)},
	}))
}

// Answer replies to a question the harness asked.
func (s *ChatService) Answer(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	text string,
) error {
	return s.reply(ctx, actor, id, text,
		[]models.ChatState{models.ChatAsking}, models.ChatEventAnswer)
}

// reply records the person's text and puts the session to work, when it is in the
// state that waits for it.
func (s *ChatService) reply(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	text string,
	waiting []models.ChatState,
	kind string,
) error {
	if err := requireChatActor(actor); err != nil {
		return err
	}
	text, err := cleanChatMessage(text)
	if err != nil {
		return err
	}
	// Not found stays distinct from a session in the wrong state.
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return err
	}
	_, err = s.chats.Transition(
		ctx, id, waiting, models.ChatWorking)
	if errors.Is(err, storage.ErrConflict) {
		return conflict("the session is not waiting for a " + describeWait(kind))
	}
	if err != nil {
		return err
	}
	if kind == models.ChatEventAnswer {
		if err = s.clearOwnerWait(ctx, session); err != nil {
			return err
		}
	}
	return s.chats.Append(ctx, id,
		[]models.ChatEventInput{{Kind: kind, Payload: text}})
}

// clearOwnerWait ends the owner wait on the session's task: the owner answered.
func (s *ChatService) clearOwnerWait(
	ctx context.Context,
	session *models.ChatSession,
) error {
	if session.TaskID == uuid.Nil {
		return nil
	}
	return ClearOwnerWait(ctx, s.tasks, session.TaskID)
}

// resume starts a paused chat again and hands it the message that woke it.
func (s *ChatService) resume(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	text string,
) error {
	text, err := cleanChatMessage(text)
	if err != nil {
		return err
	}
	if _, err = s.chats.Reopen(ctx, id, actor.String()); err != nil {
		if errors.Is(err, storage.ErrConflict) {
			return conflict("the runner is already running as many jobs as it allows")
		}
		return err
	}
	return s.chats.Append(ctx, id,
		[]models.ChatEventInput{{Kind: models.ChatEventMessage, Payload: text}})
}

// cleanChatMessage trims a person's text and checks its length.
func cleanChatMessage(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", badRequest("the message is empty")
	}
	if utf8.RuneCountInString(text) > maxChatMessageLen {
		return "", badRequest("the message is too long")
	}
	return text, nil
}

func describeWait(kind string) string {
	if kind == models.ChatEventAnswer {
		return "answer"
	}
	return "message"
}

// Stop ends the session, keeping the report of what it left behind, and frees
// the runner's slot. A non-empty summary is posted as a comment on the
// session's task, authored by the chat's agent account (its runner when it has
// none).
func (s *ChatService) Stop(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	report, summary string,
) (*models.ChatSession, error) {
	if err := requireChatActor(actor); err != nil {
		return nil, err
	}
	report = strings.TrimSpace(report)
	if utf8.RuneCountInString(report) > maxChatReportLen {
		return nil, badRequest("the report is too long")
	}
	summary = strings.TrimSpace(summary)
	if utf8.RuneCountInString(summary) > maxChatReportLen {
		return nil, badRequest("the summary is too long")
	}
	if _, err := s.chats.Get(ctx, id); err != nil {
		return nil, err
	}
	session, err := s.chats.Stop(ctx, id, report, models.JobSucceeded)
	if errors.Is(err, storage.ErrConflict) {
		return nil, conflict("the session has already stopped")
	}
	if err != nil {
		return nil, err
	}
	if summary != "" && session.TaskID != uuid.Nil {
		author := s.summaryAuthor(ctx, session)
		if _, err = s.tasks.AddComment(ctx, session.TaskID, author, summary); err != nil {
			return nil, err
		}
	}
	return session, nil
}

// summaryAuthor is the chat job's agent account as a board actor, else the
// session's runner.
func (s *ChatService) summaryAuthor(
	ctx context.Context,
	session *models.ChatSession,
) string {
	// Attribution is best-effort: a lookup failure falls back to the runner
	// rather than failing the close.
	if s.accounts != nil {
		userID, ok, err := s.accounts.UserForJob(ctx, session.JobID)
		if err == nil && ok {
			return agentPrefix + userID.String()
		}
	}
	return "runner:" + session.RunnerID.String()
}

// HandOff closes a chat that has a repo and hands what it left to the board: the
// runner commits the changes to the chat's branch when it closes, nothing is
// pushed, and a task in Backlog names the branch. The chat's own task is updated,
// else a new one is created with title. The task records the chat's runner.
func (s *ChatService) HandOff(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	title, report string,
) (*models.ChatSession, *models.Task, error) {
	if err := requireChatActor(actor); err != nil {
		return nil, nil, err
	}
	report = strings.TrimSpace(report)
	if utf8.RuneCountInString(report) > maxChatReportLen {
		return nil, nil, badRequest("the report is too long")
	}
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case session.State == models.ChatStopped:
		return nil, nil, conflict("the session has already stopped")
	case session.State == models.ChatPaused:
		return nil, nil, conflict("the session is paused; send it a message first")
	case session.RepoID == uuid.Nil:
		return nil, nil, badRequest("the session has no repo to hand off")
	}
	task, err := s.handOffTask(ctx, actor, session, title, report)
	if err != nil {
		return nil, nil, err
	}
	err = s.tasks.SetRunner(ctx, task.ID, session.RunnerID, session.Branch)
	if err != nil {
		return nil, nil, err
	}
	if _, err = s.chats.HandOff(ctx, id, task.ID); err != nil {
		return nil, nil, stoppedIsConflict(err)
	}
	stopped, err := s.chats.Stop(ctx, id, report, models.JobSucceeded)
	if err != nil {
		return nil, nil, stoppedIsConflict(err)
	}
	return stopped, task, nil
}

// handOffTask creates the task a chat is handed off to, or appends the hand-off to
// the chat's own and moves it to Backlog. A task being worked on is a conflict.
func (s *ChatService) handOffTask(
	ctx context.Context,
	actor models.Actor,
	session *models.ChatSession,
	title, report string,
) (*models.Task, error) {
	section := handOffSection(session.Branch, clipRunes(report, maxHandOffReport))
	if session.TaskID == uuid.Nil {
		title = strings.TrimSpace(title)
		if title == "" {
			return nil, badRequest("a new task needs a title")
		}
		in, err := normalise(TaskInput{
			Title: title, Body: section, Priority: models.PriorityP2,
			Labels: nil, Status: models.StatusBacklog,
		})
		if err != nil {
			return nil, err
		}
		return s.tasks.Create(ctx, models.Task{
			ID: uuid.Nil, Number: 0, RepoID: session.RepoID, Title: in.Title,
			Body: in.Body, Status: models.StatusBacklog, Priority: in.Priority,
			Labels: in.Labels, CreatedBy: "", CreatedAt: time.Time{},
			UpdatedAt: time.Time{}, CommentCount: 0, PRURL: "", PRState: "", PRCI: "",
			PRReview: "", PRMergeable: "", PickupApproved: false, PickupBlocked: "",
			MergeSHA: "", Deploy: "", DeployReason: "", Wait: nil,
			Signals: nil,
		}, actor)
	}
	task, err := s.tasks.Get(ctx, session.TaskID)
	if err != nil {
		return nil, err
	}
	if task.Status == models.StatusInProgress || task.Status == models.StatusInReview {
		return nil, conflict("the task is being worked on")
	}
	in, err := normalise(TaskInput{
		Title: task.Title, Body: strings.TrimSpace(task.Body + "\n\n" + section),
		Priority: task.Priority, Labels: task.Labels, Status: "",
	})
	if err != nil {
		return nil, err
	}
	updated, err := s.tasks.Update(ctx, taskEdit(task.ID, in), actor)
	if err != nil {
		return nil, err
	}
	if updated.Status == models.StatusBacklog {
		return updated, nil
	}
	return moveStage(ctx, s.tasks, task.ID, models.StatusBacklog)
}

// taskEdit is the task an Update takes: the fields it replaces.
func taskEdit(id uuid.UUID, in TaskInput) models.Task {
	return models.Task{
		ID: id, Number: 0, RepoID: uuid.Nil, Title: in.Title, Body: in.Body,
		Status: "", Priority: in.Priority, Labels: in.Labels, CreatedBy: "",
		CreatedAt: time.Time{}, UpdatedAt: time.Time{}, CommentCount: 0, PRURL: "",
		PRState: "", PRCI: "", PRReview: "", PRMergeable: "", PickupApproved: false,
		PickupBlocked: "", MergeSHA: "", Deploy: "", DeployReason: "", Wait: nil,
		Signals: nil,
	}
}

func handOffSection(branch, report string) string {
	out := "## Chat hand-off\n\nThe changes are committed on branch `" + branch +
		"` on the chat's runner, not pushed."
	if report != "" {
		out += "\n\n" + report
	}
	return out
}

// Events replays a session's events with seq above afterSeq, oldest first, so a
// client resumes from the last seq it saw.
func (s *ChatService) Events(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	afterSeq, limit int,
) ([]models.ChatEvent, error) {
	if err := requireChatActor(actor); err != nil {
		return nil, err
	}
	if _, err := s.chats.Get(ctx, id); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultChatEvents
	}
	return s.chats.After(ctx, id, max(afterSeq, 0), min(limit, MaxChatEvents))
}

// RecordEvents appends what the pinned runner saw and, when state is not empty,
// moves the session to it. A runner may only write to its own sessions, and may
// not forge what the person said.
func (s *ChatService) RecordEvents(
	ctx context.Context,
	runnerID, id uuid.UUID,
	state models.ChatState,
	events []models.ChatEventInput,
) error {
	if len(events) == 0 && state == "" {
		return badRequest("nothing to record")
	}
	if len(events) > maxChatBatch {
		return badRequest("too many events in one call")
	}
	if state != "" && state != models.ChatIdle && state != models.ChatWorking &&
		state != models.ChatAsking && state != models.ChatPaused &&
		state != models.ChatLimited {
		return badRequest("invalid state")
	}
	cleaned, err := cleanChatEvents(events)
	if err != nil {
		return err
	}
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return err
	}
	if session.RunnerID != runnerID {
		return forbidden("the session belongs to another runner")
	}
	if session.State == models.ChatStopped {
		return conflict("the session has already stopped")
	}
	if len(cleaned) > 0 {
		if err = s.chats.Append(ctx, id, cleaned); err != nil {
			return stoppedIsConflict(err)
		}
	}
	if derived, offer := limitState(cleaned); derived != "" {
		state = derived
		if state == models.ChatLimited {
			_, err = s.chats.Limit(ctx, id, offer.next, offer.resets)
			return stoppedIsConflict(err)
		}
	}
	if state == "" {
		return nil
	}
	if state == models.ChatPaused {
		_, err = s.chats.Pause(ctx, id)
		return stoppedIsConflict(err)
	}
	_, err = s.chats.Transition(ctx, id, []models.ChatState{
		models.ChatIdle, models.ChatWorking, models.ChatAsking, models.ChatLimited,
	}, state)
	return stoppedIsConflict(err)
}

// limitOffer is what a limited event carries.
type limitOffer struct {
	next   string
	resets *time.Time
}

// limitState is the state the newest limited or switch event among events puts
// the chat in, with the offer of a limited one; "" when there is none.
func limitState(events []models.ChatEventInput) (models.ChatState, limitOffer) {
	var state models.ChatState
	var offer limitOffer
	for _, e := range events {
		switch e.Kind {
		case models.ChatEventSwitch:
			state, offer = models.ChatWorking, limitOffer{next: "", resets: nil}
		case models.ChatEventLimited:
			var p struct {
				Next   string    `json:"next"`
				Resets time.Time `json:"resets"`
			}
			// A payload that does not parse still limits the chat, without an offer.
			_ = json.Unmarshal([]byte(e.Payload), &p)
			state, offer = models.ChatLimited, limitOffer{next: p.Next, resets: nil}
			if !p.Resets.IsZero() {
				offer.resets = &p.Resets
			}
		}
	}
	return state, offer
}

func stoppedIsConflict(err error) error {
	if errors.Is(err, storage.ErrConflict) {
		return conflict("the session has already stopped")
	}
	return err
}

// cleanChatEvents checks the runner's events and cuts oversized payloads.
func cleanChatEvents(
	events []models.ChatEventInput,
) ([]models.ChatEventInput, error) {
	out := make([]models.ChatEventInput, 0, len(events))
	for _, e := range events {
		switch {
		case e.Kind == "" || len(e.Kind) > maxKindLen:
			return nil, badRequest("an event needs a kind of up to 40 characters")
		case e.Kind == models.ChatEventMessage || e.Kind == models.ChatEventAnswer ||
			e.Kind == models.ChatEventStopped || e.Kind == models.ChatEventAsk ||
			e.Kind == models.ChatEventSwitchRequest ||
			e.Kind == models.ChatEventRepoAttached ||
			e.Kind == models.ChatEventHandOff ||
			e.Kind == models.ChatEventAskAnswer:
			return nil, badRequest("the kind " + e.Kind + " is reserved")
		}
		out = append(out, models.ChatEventInput{Kind: e.Kind, Payload: truncate(e.Payload)})
	}
	return out, nil
}

// PurgeClosed deletes the events of chats closed more than ChatEventsKeptFor ago;
// their session rows stay as the summary.
func (s *ChatService) PurgeClosed(ctx context.Context) (int, error) {
	return s.chats.PurgeClosed(ctx, s.now().Add(-ChatEventsKeptFor))
}

// Feed returns a session with its events above afterSeq, oldest first. It checks
// no actor: the caller has authenticated the person or the pinned runner.
func (s *ChatService) Feed(
	ctx context.Context,
	id uuid.UUID,
	afterSeq, limit int,
) (*models.ChatSession, []models.ChatEvent, error) {
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if limit <= 0 {
		limit = DefaultChatEvents
	}
	events, err := s.chats.After(ctx, id, max(afterSeq, 0), min(limit, MaxChatEvents))
	return session, events, err
}

// ForRunner returns a session when it is pinned to the runner.
func (s *ChatService) ForRunner(
	ctx context.Context,
	runnerID, id uuid.UUID,
) (*models.ChatSession, error) {
	session, err := s.chats.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if session.RunnerID != runnerID {
		return nil, forbidden("the session belongs to another runner")
	}
	return session, nil
}

// End is the pinned runner closing a session it ran: it stops one that is still
// going, which the runner does when its harness died, and adds the report of what
// the session left behind to what a person's stop kept. It returns the session as
// it stands, whose KeepsWorktree tells the runner whether to remove the worktree.
func (s *ChatService) End(
	ctx context.Context,
	runnerID, id uuid.UUID,
	report string,
) (*models.ChatSession, error) {
	report = strings.TrimSpace(report)
	if utf8.RuneCountInString(report) > maxChatReportLen {
		report = string([]rune(report)[:maxChatReportLen])
	}
	session, err := s.ForRunner(ctx, runnerID, id)
	if err != nil {
		return nil, err
	}
	if session.State != models.ChatStopped {
		stopped, stopErr := s.chats.Stop(ctx, id, report, models.JobSucceeded)
		if !errors.Is(stopErr, storage.ErrConflict) {
			return stopped, stopErr
		}
		// Stopped meanwhile: the report is added to the person's.
	}
	if report == "" {
		return session, nil
	}
	if err = s.chats.AppendReport(ctx, id, report); err != nil {
		return session, err
	}
	return session, s.noteHandOff(ctx, session, report)
}

// noteHandOff adds the runner's leftover report to the body of the task a chat was
// handed off to; a body that cannot take it gets a comment instead.
func (s *ChatService) noteHandOff(
	ctx context.Context,
	session *models.ChatSession,
	report string,
) error {
	if session.HandOffTaskID == uuid.Nil {
		return nil
	}
	note := "Leftover report: " + clipRunes(report, maxHandOffReport)
	runner := models.Actor{
		Kind: models.ActorAgent, ID: "runner:" + session.RunnerID.String(),
		Browser: false, Admin: false, Via: "",
	}
	task, err := s.tasks.Get(ctx, session.HandOffTaskID)
	if err != nil {
		return err
	}
	in, err := normalise(TaskInput{
		Title: task.Title, Body: strings.TrimSpace(task.Body + "\n\n" + note),
		Priority: task.Priority, Labels: task.Labels, Status: "",
	})
	if err == nil {
		_, err = s.tasks.Update(ctx, taskEdit(task.ID, in), runner)
		return err
	}
	_, err = s.tasks.AddComment(ctx, task.ID, runner.String(), note)
	return err
}

// clipRunes cuts text to at most n runes.
func clipRunes(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n])
}

// maxStoppedQuery bounds one Stopped call.
const maxStoppedQuery = 500

// Stopped returns the stopped sessions among ids that are pinned to the runner,
// for it to remove the worktrees of chats closed while paused.
func (s *ChatService) Stopped(
	ctx context.Context,
	runnerID uuid.UUID,
	ids []uuid.UUID,
) ([]models.ChatSession, error) {
	if len(ids) > maxStoppedQuery {
		return nil, badRequest("too many chat ids")
	}
	return s.chats.StoppedAmong(ctx, runnerID, ids)
}
