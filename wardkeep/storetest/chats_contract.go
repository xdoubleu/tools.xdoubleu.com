//nolint:exhaustruct,mnd,funlen // fixtures set what a case needs
package storetest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/services"
	"tools.xdoubleu.com/wardkeep/storage"
)

const (
	chatAssistant = "assistant"
	chatOne       = "one"
	chatTwo       = "two"
)

// startChat starts a session on the runner and stops it when the test ends, so
// its slot and claim do not leak into the next case.
func startChat(
	t *testing.T,
	s Stores,
	runner *models.Runner,
	repoID, taskID uuid.UUID,
) *models.ChatSession {
	t.Helper()
	ctx := context.Background()
	c, err := s.Chats.Start(ctx, models.ChatSession{
		RepoID: repoID, TaskID: taskID, Harness: models.HarnessClaudeCode,
		RunnerID: runner.ID, Branch: "chat/" + uuid.NewString(),
	}, creator)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = s.Chats.Stop(ctx, c.ID, "", models.JobCancelled) })
	// Sessions are ordered by creation time, so keep the stamps apart.
	time.Sleep(2 * time.Millisecond)
	return c
}

func chatEvents(t *testing.T, s Stores, id uuid.UUID) []models.ChatEvent {
	t.Helper()
	events, err := s.Chats.After(context.Background(), id, 0, services.MaxChatEvents)
	require.NoError(t, err)
	return events
}

func chatsContract(t *testing.T, s Stores) {
	ctx := context.Background()
	runner := pairedRunner(t, s)
	require.NoError(t, s.Runners.SetMaxJobs(ctx, runner.ID, 10))
	repo := newRepo(t, s)
	task := newTask(t, s, repo, "chat task")

	t.Run("start pins the session and runs its chat job", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, task.ID)
		assert.NotEqual(t, uuid.Nil, c.ID)
		assert.Equal(t, models.ChatIdle, c.State)
		assert.Equal(t, repo.ID, c.RepoID)
		assert.Equal(t, task.ID, c.TaskID)
		assert.Equal(t, runner.ID, c.RunnerID)
		assert.Equal(t, models.HarnessClaudeCode, c.Harness)
		assert.Equal(t, creator, c.CreatedBy)
		assert.Zero(t, c.LastSeq)
		assert.Nil(t, c.StoppedAt)
		assert.Equal(t, uuid.Nil, c.HandOffTaskID)

		job, err := s.Jobs.Get(ctx, c.JobID)
		require.NoError(t, err)
		assert.Equal(t, models.JobRunning, job.Status)
		assert.Equal(t, models.JobKindChat, job.Kind)
		assert.Equal(t, repo.ID, job.RepoID)
		require.NotNil(t, job.RunnerID)
		assert.Equal(t, runner.ID, *job.RunnerID)

		got, err := s.Chats.Get(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, c.ID, got.ID)
		byJob, err := s.Chats.ForJob(ctx, c.JobID)
		require.NoError(t, err)
		assert.Equal(t, c.ID, byJob.ID)
	})

	t.Run("a repo-less session is allowed", func(t *testing.T) {
		c := startChat(t, s, runner, uuid.Nil, uuid.Nil)
		assert.Equal(t, uuid.Nil, c.RepoID)
		assert.Equal(t, uuid.Nil, c.TaskID)
	})

	t.Run("unknown sessions are not found", func(t *testing.T) {
		_, err := s.Chats.Get(ctx, uuid.New())
		require.ErrorIs(t, err, storage.ErrNotFound)
		_, err = s.Chats.ForJob(ctx, uuid.New())
		require.ErrorIs(t, err, storage.ErrNotFound)
		require.ErrorIs(t, s.Chats.AppendReport(ctx, uuid.New(), "x"),
			storage.ErrNotFound)
		_, err = s.Chats.StopForJob(ctx, uuid.New(), "x")
		require.ErrorIs(t, err, storage.ErrNotFound)
		_, err = s.Chats.ClaimFor(ctx, uuid.New())
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("events are numbered and keep their order", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		require.NoError(t, s.Chats.Append(ctx, c.ID, []models.ChatEventInput{
			{Kind: models.ChatEventMessage, Payload: chatOne},
			{Kind: chatAssistant, Payload: chatTwo},
		}))
		require.NoError(t, s.Chats.Append(ctx, c.ID, []models.ChatEventInput{
			{Kind: chatAssistant, Payload: "three"},
		}))

		events := chatEvents(t, s, c.ID)
		require.Len(t, events, 3)
		for i, want := range []string{chatOne, chatTwo, "three"} {
			assert.Equal(t, i+1, events[i].Seq)
			assert.Equal(t, want, events[i].Payload)
			assert.Equal(t, c.ID, events[i].SessionID)
			assert.WithinDuration(t, time.Now(), events[i].CreatedAt, time.Minute)
		}
		assert.Equal(t, models.ChatEventMessage, events[0].Kind)

		after, err := s.Chats.After(ctx, c.ID, 1, 1)
		require.NoError(t, err)
		require.Len(t, after, 1)
		assert.Equal(t, 2, after[0].Seq)

		got, err := s.Chats.Get(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, 3, got.LastSeq)
		assert.Equal(t, chatOne, got.LastMessage, "an assistant event is no message")
	})

	t.Run("the last message is the person's, cut short", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		require.NoError(t, s.Chats.Append(ctx, c.ID, []models.ChatEventInput{
			{Kind: models.ChatEventAnswer, Payload: strings.Repeat("é", 300)},
		}))
		got, err := s.Chats.Get(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, strings.Repeat("é", 200), got.LastMessage)
	})

	t.Run("a stopped or unknown session takes no events", func(t *testing.T) {
		require.ErrorIs(t, s.Chats.Append(ctx, uuid.New(),
			[]models.ChatEventInput{{Kind: "x", Payload: "y"}}), storage.ErrConflict)

		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err := s.Chats.Stop(ctx, c.ID, "done", models.JobSucceeded)
		require.NoError(t, err)
		require.ErrorIs(t, s.Chats.Append(ctx, c.ID,
			[]models.ChatEventInput{{Kind: "x", Payload: "y"}}), storage.ErrConflict)
		_, err = s.Chats.Ask(ctx, c.ID, "q")
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("ask appends the question and waits for the answer", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		require.NoError(t, s.Chats.Append(ctx, c.ID,
			[]models.ChatEventInput{{Kind: chatAssistant, Payload: "hi"}}))
		seq, err := s.Chats.Ask(ctx, c.ID, "which one?")
		require.NoError(t, err)
		assert.Equal(t, 2, seq)

		got, err := s.Chats.Get(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, models.ChatAsking, got.State)
		assert.Equal(t, 2, got.LastSeq)
		events := chatEvents(t, s, c.ID)
		require.Len(t, events, 2)
		assert.Equal(t, models.ChatEventAsk, events[1].Kind)
		assert.Equal(t, "which one?", events[1].Payload)

		_, err = s.Chats.Ask(ctx, uuid.New(), "q")
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("a transition needs one of the from states", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err := s.Chats.Transition(ctx, c.ID,
			[]models.ChatState{models.ChatAsking}, models.ChatWorking)
		require.ErrorIs(t, err, storage.ErrConflict)

		got, err := s.Chats.Transition(ctx, c.ID,
			[]models.ChatState{models.ChatAsking, models.ChatIdle}, models.ChatWorking)
		require.NoError(t, err)
		assert.Equal(t, models.ChatWorking, got.State)
		_, err = s.Chats.Transition(ctx, uuid.New(),
			[]models.ChatState{models.ChatIdle}, models.ChatWorking)
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("a limit keeps its offer until the chat leaves it", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		resets := time.Now().Add(time.Hour)
		limited, err := s.Chats.Limit(ctx, c.ID, "opencode", &resets)
		require.NoError(t, err)
		assert.Equal(t, models.ChatLimited, limited.State)
		assert.Equal(t, "opencode", limited.NextHarness)
		require.NotNil(t, limited.LimitResets)
		assert.WithinDuration(t, resets, *limited.LimitResets, time.Second)

		same, err := s.Chats.Transition(ctx, c.ID,
			[]models.ChatState{models.ChatLimited}, models.ChatLimited)
		require.NoError(t, err)
		assert.Equal(t, "opencode", same.NextHarness)

		back, err := s.Chats.Transition(ctx, c.ID,
			[]models.ChatState{models.ChatLimited}, models.ChatWorking)
		require.NoError(t, err)
		assert.Empty(t, back.NextHarness)
		assert.Nil(t, back.LimitResets)

		idle := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err = s.Chats.Pause(ctx, idle.ID)
		require.NoError(t, err)
		_, err = s.Chats.Limit(ctx, idle.ID, "", nil)
		require.ErrorIs(t, err, storage.ErrConflict, "a paused chat cannot limit")
	})

	t.Run("a repo attaches once to a repo-less session", func(t *testing.T) {
		c := startChat(t, s, runner, uuid.Nil, uuid.Nil)
		attached, err := s.Chats.AttachRepo(ctx, c.ID, repo.ID, models.ChatEventInput{
			Kind: models.ChatEventRepoAttached, Payload: "{}",
		})
		require.NoError(t, err)
		assert.Equal(t, repo.ID, attached.RepoID)
		assert.Equal(t, 1, attached.LastSeq)

		job, err := s.Jobs.Get(ctx, c.JobID)
		require.NoError(t, err)
		assert.Equal(t, repo.ID, job.RepoID)
		events := chatEvents(t, s, c.ID)
		require.Len(t, events, 1)
		assert.Equal(t, models.ChatEventRepoAttached, events[0].Kind)

		_, err = s.Chats.AttachRepo(ctx, c.ID, repo.ID, models.ChatEventInput{
			Kind: models.ChatEventRepoAttached,
		})
		require.ErrorIs(t, err, storage.ErrConflict)

		stopped := startChat(t, s, runner, uuid.Nil, uuid.Nil)
		_, err = s.Chats.Stop(ctx, stopped.ID, "", models.JobSucceeded)
		require.NoError(t, err)
		_, err = s.Chats.AttachRepo(ctx, stopped.ID, repo.ID, models.ChatEventInput{
			Kind: models.ChatEventRepoAttached,
		})
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("a hand-off records the task and tells the runner", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		handed, err := s.Chats.HandOff(ctx, c.ID, task.ID)
		require.NoError(t, err)
		assert.Equal(t, task.ID, handed.HandOffTaskID)
		assert.Equal(t, 1, handed.LastSeq)
		assert.True(t, handed.KeepsWorktree())
		events := chatEvents(t, s, c.ID)
		require.Len(t, events, 1)
		assert.Equal(t, models.ChatEventHandOff, events[0].Kind)

		paused := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err = s.Chats.Pause(ctx, paused.ID)
		require.NoError(t, err)
		_, err = s.Chats.HandOff(ctx, paused.ID, task.ID)
		require.ErrorIs(t, err, storage.ErrConflict)
		_, err = s.Chats.HandOff(ctx, uuid.New(), task.ID)
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("stop keeps the report and finishes the job once", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		stopped, err := s.Chats.Stop(ctx, c.ID, "all done", models.JobSucceeded)
		require.NoError(t, err)
		assert.Equal(t, models.ChatStopped, stopped.State)
		assert.Equal(t, "all done", stopped.Report)
		assert.Equal(t, 1, stopped.LastSeq)
		require.NotNil(t, stopped.StoppedAt)

		job, err := s.Jobs.Get(ctx, c.JobID)
		require.NoError(t, err)
		assert.Equal(t, models.JobSucceeded, job.Status)
		assert.Equal(t, "all done", job.Outcome)
		assert.NotNil(t, job.FinishedAt)

		events := chatEvents(t, s, c.ID)
		require.Len(t, events, 1)
		assert.Equal(t, models.ChatEventStopped, events[0].Kind)
		assert.Equal(t, "all done", events[0].Payload)

		_, err = s.Chats.Stop(ctx, c.ID, "again", models.JobFailed)
		require.ErrorIs(t, err, storage.ErrConflict)
		_, err = s.Chats.Stop(ctx, uuid.New(), "", models.JobFailed)
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("a chat job that ended stops its session as lost", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		stopped, err := s.Chats.StopForJob(ctx, c.JobID, "runner went away")
		require.NoError(t, err)
		assert.Equal(t, c.ID, stopped.ID)
		assert.Equal(t, models.ChatStopped, stopped.State)
		assert.Equal(t, "runner went away", stopped.Report)
		job, err := s.Jobs.Get(ctx, c.JobID)
		require.NoError(t, err)
		assert.Equal(t, models.JobLost, job.Status)

		_, err = s.Chats.StopForJob(ctx, c.JobID, "again")
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("a report appends after what a stop set", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		require.NoError(t, s.Chats.AppendReport(ctx, c.ID, "first"))
		require.NoError(t, s.Chats.AppendReport(ctx, c.ID, "second"))
		got, err := s.Chats.Get(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, "first\n\nsecond", got.Report)
	})

	t.Run("the runner claims unclaimed sessions oldest first", func(t *testing.T) {
		for {
			if _, err := s.Chats.ClaimFor(ctx, runner.ID); err != nil {
				require.ErrorIs(t, err, storage.ErrNotFound)
				break
			}
		}
		older := startChat(t, s, runner, repo.ID, uuid.Nil)
		newer := startChat(t, s, runner, repo.ID, uuid.Nil)
		stopped := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err := s.Chats.Stop(ctx, stopped.ID, "", models.JobSucceeded)
		require.NoError(t, err)

		first, err := s.Chats.ClaimFor(ctx, runner.ID)
		require.NoError(t, err)
		assert.Equal(t, older.ID, first.ID)
		second, err := s.Chats.ClaimFor(ctx, runner.ID)
		require.NoError(t, err)
		assert.Equal(t, newer.ID, second.ID)
		_, err = s.Chats.ClaimFor(ctx, runner.ID)
		require.ErrorIs(t, err, storage.ErrNotFound)
	})

	t.Run("only an idle session pauses, and reopening restarts it", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err := s.Chats.Reopen(ctx, c.ID, creator)
		require.ErrorIs(t, err, storage.ErrConflict, "a running chat is not paused")

		_, err = s.Chats.Transition(ctx, c.ID,
			[]models.ChatState{models.ChatIdle}, models.ChatWorking)
		require.NoError(t, err)
		_, err = s.Chats.Pause(ctx, c.ID)
		require.ErrorIs(t, err, storage.ErrConflict)
		_, err = s.Chats.Transition(ctx, c.ID,
			[]models.ChatState{models.ChatWorking}, models.ChatIdle)
		require.NoError(t, err)

		paused, err := s.Chats.Pause(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, models.ChatPaused, paused.State)
		old, err := s.Jobs.Get(ctx, c.JobID)
		require.NoError(t, err)
		assert.Equal(t, models.JobSucceeded, old.Status)

		_, err = s.Chats.ClaimFor(ctx, runner.ID)
		for err == nil {
			_, err = s.Chats.ClaimFor(ctx, runner.ID)
		}
		reopened, err := s.Chats.Reopen(ctx, c.ID, creator)
		require.NoError(t, err)
		assert.Equal(t, models.ChatWorking, reopened.State)
		assert.NotEqual(t, c.JobID, reopened.JobID)
		job, err := s.Jobs.Get(ctx, reopened.JobID)
		require.NoError(t, err)
		assert.Equal(t, models.JobRunning, job.Status)
		assert.Equal(t, models.JobKindChat, job.Kind)
		assert.Equal(t, repo.ID, job.RepoID)

		claimed, err := s.Chats.ClaimFor(ctx, runner.ID)
		require.NoError(t, err)
		assert.Equal(t, c.ID, claimed.ID, "reopening unclaims the session")

		_, err = s.Chats.Reopen(ctx, uuid.New(), creator)
		require.ErrorIs(t, err, storage.ErrConflict)
	})

	t.Run("a runner at its job cap starts and reopens nothing", func(t *testing.T) {
		paused := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err := s.Chats.Pause(ctx, paused.ID)
		require.NoError(t, err)

		require.NoError(t, s.Runners.SetMaxJobs(ctx, runner.ID, 1))
		t.Cleanup(func() { _ = s.Runners.SetMaxJobs(ctx, runner.ID, 10) })

		full := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err = s.Chats.Start(ctx, models.ChatSession{
			RepoID: repo.ID, Harness: models.HarnessClaudeCode, RunnerID: runner.ID,
			Branch: "chat/full",
		}, creator)
		require.ErrorIs(t, err, storage.ErrConflict)
		_, err = s.Chats.Reopen(ctx, paused.ID, creator)
		require.ErrorIs(t, err, storage.ErrConflict)

		_, err = s.Chats.Stop(ctx, full.ID, "", models.JobSucceeded)
		require.NoError(t, err)
		_, err = s.Chats.Reopen(ctx, paused.ID, creator)
		require.NoError(t, err, "the freed slot is taken")
	})

	t.Run("closed chats lose their events but keep their row", func(t *testing.T) {
		c := startChat(t, s, runner, repo.ID, uuid.Nil)
		require.NoError(t, s.Chats.Append(ctx, c.ID,
			[]models.ChatEventInput{{Kind: models.ChatEventMessage, Payload: "hi"}}))
		open := startChat(t, s, runner, repo.ID, uuid.Nil)
		require.NoError(t, s.Chats.Append(ctx, open.ID,
			[]models.ChatEventInput{{Kind: models.ChatEventMessage, Payload: "hi"}}))
		_, err := s.Chats.Stop(ctx, c.ID, "bye", models.JobSucceeded)
		require.NoError(t, err)

		purged, err := s.Chats.PurgeClosed(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		assert.Zero(t, purged, "not closed before the cutoff")

		purged, err = s.Chats.PurgeClosed(ctx, time.Now().Add(time.Hour))
		require.NoError(t, err)
		assert.GreaterOrEqual(t, purged, 1)
		assert.Empty(t, chatEvents(t, s, c.ID))
		assert.NotEmpty(t, chatEvents(t, s, open.ID), "an open chat keeps its events")
		got, err := s.Chats.Get(ctx, c.ID)
		require.NoError(t, err)
		assert.Equal(t, "bye", got.Report)

		purged, err = s.Chats.PurgeClosed(ctx, time.Now().Add(time.Hour))
		require.NoError(t, err)
		assert.Zero(t, purged, "a session purges once")
	})

	t.Run("stopped sessions among ids are the runner's own", func(t *testing.T) {
		gone := startChat(t, s, runner, repo.ID, uuid.Nil)
		live := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err := s.Chats.Stop(ctx, gone.ID, "", models.JobSucceeded)
		require.NoError(t, err)

		got, err := s.Chats.StoppedAmong(ctx, runner.ID,
			[]uuid.UUID{gone.ID, live.ID, uuid.New()})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, gone.ID, got[0].ID)

		got, err = s.Chats.StoppedAmong(ctx, uuid.New(), []uuid.UUID{gone.ID})
		require.NoError(t, err)
		assert.Empty(t, got)
		got, err = s.Chats.StoppedAmong(ctx, runner.ID, nil)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("a list shows the newest first, active ones on request", func(t *testing.T) {
		before, err := s.Chats.List(ctx, true, services.MaxChatSessions)
		require.NoError(t, err)
		for _, c := range before {
			_, err = s.Chats.Stop(ctx, c.ID, "", models.JobSucceeded)
			require.NoError(t, err)
		}
		older := startChat(t, s, runner, repo.ID, uuid.Nil)
		newer := startChat(t, s, runner, repo.ID, uuid.Nil)
		done := startChat(t, s, runner, repo.ID, uuid.Nil)
		_, err = s.Chats.Stop(ctx, done.ID, "", models.JobSucceeded)
		require.NoError(t, err)

		active, err := s.Chats.List(ctx, true, services.MaxChatSessions)
		require.NoError(t, err)
		require.Len(t, active, 2)
		assert.Equal(t, newer.ID, active[0].ID)
		assert.Equal(t, older.ID, active[1].ID)

		all, err := s.Chats.List(ctx, false, services.MaxChatSessions)
		require.NoError(t, err)
		require.GreaterOrEqual(t, len(all), 3)
		assert.Equal(t, done.ID, all[0].ID)

		limited, err := s.Chats.List(ctx, false, 1)
		require.NoError(t, err)
		assert.Len(t, limited, 1)
	})
}
