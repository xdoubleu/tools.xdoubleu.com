package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/storage"
)

// maxLastMessage is how many characters of a message the list keeps.
const maxLastMessage = 200

type chats struct {
	db *sql.DB
}

const chatColumns = `id, COALESCE(repo_id, ''), COALESCE(task_id, ''), harness,
	runner_id, COALESCE(job_id, ''), state, branch, report, last_seq, created_by,
	created_at, updated_at, stopped_at, last_message, limit_next_harness,
	limit_resets_at, COALESCE(handoff_task_id, '')`

func scanChat(row rowScanner) (*models.ChatSession, error) {
	var c models.ChatSession
	var repoID, taskID, jobID, handOffID string
	var created, updated int64
	var stopped, resets sql.NullInt64
	err := row.Scan(&c.ID, &repoID, &taskID, &c.Harness, &c.RunnerID, &jobID,
		&c.State, &c.Branch, &c.Report, &c.LastSeq, &c.CreatedBy, &created,
		&updated, &stopped, &c.LastMessage, &c.NextHarness, &resets, &handOffID)
	if err != nil {
		return nil, storageErr(err)
	}
	c.RepoID, c.TaskID = parseUUID(repoID), parseUUID(taskID)
	c.JobID, c.HandOffTaskID = parseUUID(jobID), parseUUID(handOffID)
	c.CreatedAt, c.UpdatedAt = fromMicros(created), fromMicros(updated)
	c.StoppedAt, c.LimitResets = timePtr(stopped), timePtr(resets)
	return &c, nil
}

func collectChats(rows *sql.Rows) ([]models.ChatSession, error) {
	defer rows.Close()
	var out []models.ChatSession
	for rows.Next() {
		c, err := scanChat(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func staleToConflict(err error) error {
	if errors.Is(err, storage.ErrNotFound) {
		return storage.ErrConflict
	}
	return err
}

func getChat(
	ctx context.Context,
	q queryer,
	id uuid.UUID,
) (*models.ChatSession, error) {
	return scanChat(q.QueryRowContext(ctx,
		`SELECT `+chatColumns+` FROM chat_sessions WHERE id = ?`, id))
}

// reserveSlot reports a conflict when the runner already runs its maxJobs jobs.
func reserveSlot(ctx context.Context, tx *sql.Tx, runnerID uuid.UUID) error {
	var maxJobs, running int
	if err := tx.QueryRowContext(ctx,
		`SELECT max_jobs FROM runners WHERE id = ?`, runnerID).Scan(&maxJobs); err != nil {
		return storageErr(err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM jobs WHERE status = 'running' AND runner_id = ?`,
		runnerID).Scan(&running); err != nil {
		return err
	}
	if running >= maxJobs {
		return storage.ErrConflict
	}
	return nil
}

// Start pins a new session to its runner and creates its running chat job, unless
// the runner already runs its maxJobs, which is a conflict.
func (r *chats) Start(
	ctx context.Context,
	c models.ChatSession,
	createdBy string,
) (*models.ChatSession, error) {
	var out *models.ChatSession
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		if err := reserveSlot(ctx, tx, c.RunnerID); err != nil {
			return err
		}
		at := micros(now())
		jobID := uuid.New()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO jobs (id, kind, repo_id, harness, prompt, branch, status,
				created_by, runner_id, created_at, started_at, last_check_in)
			VALUES (?, 'chat', ?, ?, '', ?, 'running', ?, ?, ?, ?, ?)`,
			jobID, nullUUID(c.RepoID), c.Harness, c.Branch, createdBy, c.RunnerID,
			at, at, at); err != nil {
			return storageErr(err)
		}
		id := uuid.New()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chat_sessions (id, repo_id, task_id, harness, runner_id,
				job_id, branch, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, nullUUID(c.RepoID), nullUUID(c.TaskID), c.Harness, c.RunnerID, jobID,
			c.Branch, createdBy, at, at); err != nil {
			return storageErr(err)
		}
		var err error
		out, err = getChat(ctx, tx, id)
		return err
	})
	return out, err
}

// Get returns one session.
func (r *chats) Get(ctx context.Context, id uuid.UUID) (*models.ChatSession, error) {
	return getChat(ctx, r.db, id)
}

// ForJob returns the session of a chat job.
func (r *chats) ForJob(
	ctx context.Context,
	jobID uuid.UUID,
) (*models.ChatSession, error) {
	return scanChat(r.db.QueryRowContext(ctx,
		`SELECT `+chatColumns+` FROM chat_sessions WHERE job_id = ?`, jobID))
}

// AttachRepo sets the repo of an open session that has none, on the session and
// its job, and appends event. A stopped session or one with a repo is a conflict.
func (r *chats) AttachRepo(
	ctx context.Context,
	id, repoID uuid.UUID,
	event models.ChatEventInput,
) (*models.ChatSession, error) {
	var out *models.ChatSession
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		var jobID string
		err := tx.QueryRowContext(ctx, `
			UPDATE chat_sessions SET repo_id = ?, updated_at = ?
			WHERE id = ? AND repo_id IS NULL AND state <> 'stopped'
			RETURNING COALESCE(job_id, '')`,
			repoID, micros(now()), id).Scan(&jobID)
		if err != nil {
			return staleToConflict(storageErr(err))
		}
		if _, err = tx.ExecContext(ctx,
			`UPDATE jobs SET repo_id = ? WHERE id = ?`, repoID, jobID); err != nil {
			return storageErr(err)
		}
		if err = appendChatEvents(ctx, tx, id,
			[]models.ChatEventInput{event}, false); err != nil {
			return err
		}
		out, err = getChat(ctx, tx, id)
		return err
	})
	return out, err
}

// HandOff records the task a session is handed off to and appends the handoff
// event. A stopped or paused session is a conflict.
func (r *chats) HandOff(
	ctx context.Context,
	id, taskID uuid.UUID,
) (*models.ChatSession, error) {
	var out *models.ChatSession
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE chat_sessions SET handoff_task_id = ?, updated_at = ?
			WHERE id = ? AND state NOT IN ('stopped', 'paused')`,
			taskID, micros(now()), id)
		if err != nil {
			return storageErr(err)
		}
		if err = needRow(res); err != nil {
			return staleToConflict(err)
		}
		if err = appendChatEvents(ctx, tx, id, []models.ChatEventInput{
			{Kind: models.ChatEventHandOff, Payload: ""},
		}, false); err != nil {
			return err
		}
		out, err = getChat(ctx, tx, id)
		return err
	})
	return out, err
}

// List returns the newest sessions first, without the stopped ones when
// activeOnly.
func (r *chats) List(
	ctx context.Context,
	activeOnly bool,
	limit int,
) ([]models.ChatSession, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+chatColumns+` FROM chat_sessions
		WHERE NOT ? OR state <> 'stopped'
		ORDER BY created_at DESC, id LIMIT ?`, activeOnly, limit)
	if err != nil {
		return nil, err
	}
	out, err := collectChats(rows)
	if out == nil {
		out = []models.ChatSession{}
	}
	return out, err
}

// Transition moves a session from one of the from states to the new state; a
// session in none of them is a conflict.
func (r *chats) Transition(
	ctx context.Context,
	id uuid.UUID,
	from []models.ChatState,
	to models.ChatState,
) (*models.ChatSession, error) {
	args := []any{to, micros(now()), to, to, id}
	for _, f := range from {
		args = append(args, f)
	}
	c, err := scanChat(r.db.QueryRowContext(ctx, `
		UPDATE chat_sessions SET state = ?, updated_at = ?,
			limit_next_harness = CASE WHEN ? = 'limited' THEN limit_next_harness ELSE '' END,
			limit_resets_at = CASE WHEN ? = 'limited' THEN limit_resets_at END
		WHERE id = ? AND state IN (`+placeholders(len(from))+`)
		RETURNING `+chatColumns, args...))
	return c, staleToConflict(err)
}

// Limit moves a going session to limited, keeping the harness to offer and when
// the limit lifts; a stopped or paused session is a conflict.
func (r *chats) Limit(
	ctx context.Context,
	id uuid.UUID,
	next string,
	resets *time.Time,
) (*models.ChatSession, error) {
	c, err := scanChat(r.db.QueryRowContext(ctx, `
		UPDATE chat_sessions
		SET state = 'limited', limit_next_harness = ?, limit_resets_at = ?,
			updated_at = ?
		WHERE id = ? AND state IN ('idle', 'working', 'asking', 'limited')
		RETURNING `+chatColumns, next, nullMicros(resets), micros(now()), id))
	return c, staleToConflict(err)
}

// Append adds events to an unstopped session, numbered after its newest; a
// stopped or unknown session is a conflict.
func (r *chats) Append(
	ctx context.Context,
	id uuid.UUID,
	events []models.ChatEventInput,
) error {
	return inTx(ctx, r.db, func(tx *sql.Tx) error {
		return appendChatEvents(ctx, tx, id, events, false)
	})
}

func appendChatEvents(
	ctx context.Context,
	tx *sql.Tx,
	id uuid.UUID,
	events []models.ChatEventInput,
	toStopped bool,
) error {
	lastMessage := ""
	for _, e := range events {
		if e.Kind == models.ChatEventMessage || e.Kind == models.ChatEventAnswer {
			lastMessage = clip(e.Payload, maxLastMessage)
		}
	}
	at := micros(now())
	var last int
	err := tx.QueryRowContext(ctx, `
		UPDATE chat_sessions
		SET last_seq = last_seq + ?, updated_at = ?,
			last_message = CASE WHEN ? = '' THEN last_message ELSE ? END
		WHERE id = ? AND (state <> 'stopped' OR ?)
		RETURNING last_seq`,
		len(events), at, lastMessage, lastMessage, id, toStopped).Scan(&last)
	if err != nil {
		return staleToConflict(storageErr(err))
	}
	for i, e := range events {
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO chat_events (session_id, seq, kind, payload, created_at)
			VALUES (?, ?, ?, ?, ?)`,
			id, last-len(events)+i+1, e.Kind, e.Payload, at); err != nil {
			return storageErr(err)
		}
	}
	return nil
}

// After lists a session's events with seq above afterSeq, oldest first.
func (r *chats) After(
	ctx context.Context,
	id uuid.UUID,
	afterSeq, limit int,
) ([]models.ChatEvent, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT session_id, seq, kind, payload, created_at
		FROM chat_events WHERE session_id = ? AND seq > ?
		ORDER BY seq LIMIT ?`, id, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.ChatEvent{}
	for rows.Next() {
		var e models.ChatEvent
		var created int64
		if err = rows.Scan(&e.SessionID, &e.Seq, &e.Kind, &e.Payload,
			&created); err != nil {
			return nil, err
		}
		e.CreatedAt = fromMicros(created)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Ask appends a question event and moves the session to asking in one step; a
// stopped or unknown session is a conflict.
func (r *chats) Ask(ctx context.Context, id uuid.UUID, payload string) (int, error) {
	var seq int
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		at := micros(now())
		err := tx.QueryRowContext(ctx, `
			UPDATE chat_sessions
			SET last_seq = last_seq + 1, state = 'asking', updated_at = ?
			WHERE id = ? AND state <> 'stopped'
			RETURNING last_seq`, at, id).Scan(&seq)
		if err != nil {
			return staleToConflict(storageErr(err))
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO chat_events (session_id, seq, kind, payload, created_at)
			VALUES (?, ?, ?, ?, ?)`, id, seq, models.ChatEventAsk, payload, at)
		return storageErr(err)
	})
	return seq, err
}

// Stop ends a session that is still going: it keeps the report, appends the
// stopped event and finishes the chat job, which frees the runner's slot. A
// session that already stopped is a conflict.
func (r *chats) Stop(
	ctx context.Context,
	id uuid.UUID,
	report string,
	jobStatus models.JobStatus,
) (*models.ChatSession, error) {
	var out *models.ChatSession
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		at := micros(now())
		var jobID string
		err := tx.QueryRowContext(ctx, `
			UPDATE chat_sessions
			SET state = 'stopped', report = ?, stopped_at = ?, updated_at = ?
			WHERE id = ? AND state <> 'stopped'
			RETURNING COALESCE(job_id, '')`, report, at, at, id).Scan(&jobID)
		if err != nil {
			return staleToConflict(storageErr(err))
		}
		if err = appendChatEvents(ctx, tx, id, []models.ChatEventInput{
			{Kind: models.ChatEventStopped, Payload: report},
		}, true); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `
			UPDATE jobs SET status = ?, finished_at = ?, outcome = ?
			WHERE id = ? AND status = 'running'`,
			jobStatus, at, report, jobID); err != nil {
			return storageErr(err)
		}
		out, err = getChat(ctx, tx, id)
		return err
	})
	return out, err
}

// StopForJob stops the unstopped session of a chat job that ended without it,
// keeping the reason as its report; none is not found.
func (r *chats) StopForJob(
	ctx context.Context,
	jobID uuid.UUID,
	report string,
) (*models.ChatSession, error) {
	var id uuid.UUID
	if err := r.db.QueryRowContext(ctx, `
		SELECT id FROM chat_sessions WHERE job_id = ? AND state <> 'stopped'`,
		jobID).Scan(&id); err != nil {
		return nil, storageErr(err)
	}
	return r.Stop(ctx, id, report, models.JobLost)
}

// ClaimFor marks the oldest unclaimed, unstopped session pinned to the runner as
// claimed and returns it; none is not found.
func (r *chats) ClaimFor(
	ctx context.Context,
	runnerID uuid.UUID,
) (*models.ChatSession, error) {
	return scanChat(r.db.QueryRowContext(ctx, `
		UPDATE chat_sessions SET claimed_at = ?
		WHERE id = (
			SELECT id FROM chat_sessions
			WHERE runner_id = ? AND claimed_at IS NULL AND state <> 'stopped'
			ORDER BY created_at, id LIMIT 1
		)
		RETURNING `+chatColumns, micros(now()), runnerID))
}

// AppendReport adds text to a session's report, after what a person's stop set.
func (r *chats) AppendReport(ctx context.Context, id uuid.UUID, text string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE chat_sessions
		SET report = CASE WHEN report = '' THEN ? ELSE report || char(10, 10) || ? END,
			updated_at = ?
		WHERE id = ?`, text, text, micros(now()), id)
	if err != nil {
		return err
	}
	return needRow(res)
}

// Pause finishes an idle session's chat job, which frees the runner's slot, and
// moves it to paused. A session in another state is a conflict.
func (r *chats) Pause(ctx context.Context, id uuid.UUID) (*models.ChatSession, error) {
	var out *models.ChatSession
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		at := micros(now())
		var jobID string
		err := tx.QueryRowContext(ctx, `
			UPDATE chat_sessions SET state = 'paused', updated_at = ?
			WHERE id = ? AND state = 'idle'
			RETURNING COALESCE(job_id, '')`, at, id).Scan(&jobID)
		if err != nil {
			return staleToConflict(storageErr(err))
		}
		if _, err = tx.ExecContext(ctx, `
			UPDATE jobs SET status = 'succeeded', finished_at = ?,
				outcome = 'Paused after sitting idle.'
			WHERE id = ? AND status = 'running'`, at, jobID); err != nil {
			return storageErr(err)
		}
		out, err = getChat(ctx, tx, id)
		return err
	})
	return out, err
}

// Reopen takes a paused session back to working on a new running chat job and
// unclaims it. A runner at its job cap or a session that is not paused is a
// conflict.
func (r *chats) Reopen(
	ctx context.Context,
	id uuid.UUID,
	createdBy string,
) (*models.ChatSession, error) {
	var out *models.ChatSession
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		var runnerID uuid.UUID
		if err := tx.QueryRowContext(ctx, `
			SELECT runner_id FROM chat_sessions WHERE id = ? AND state = 'paused'`,
			id).Scan(&runnerID); err != nil {
			return staleToConflict(storageErr(err))
		}
		if err := reserveSlot(ctx, tx, runnerID); err != nil {
			return err
		}
		at := micros(now())
		jobID := uuid.New()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO jobs (id, kind, repo_id, harness, prompt, branch, status,
				created_by, runner_id, created_at, started_at, last_check_in)
			SELECT ?, 'chat', repo_id, harness, '', branch, 'running', ?, runner_id,
				?, ?, ?
			FROM chat_sessions WHERE id = ?`,
			jobID, createdBy, at, at, at, id); err != nil {
			return storageErr(err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE chat_sessions
			SET state = 'working', job_id = ?, claimed_at = NULL, updated_at = ?
			WHERE id = ?`, jobID, at, id); err != nil {
			return storageErr(err)
		}
		var err error
		out, err = getChat(ctx, tx, id)
		return err
	})
	return out, err
}

// PurgeClosed deletes the events of sessions closed before the cutoff and marks
// them, so their row stays as the summary. It returns how many sessions it purged.
func (r *chats) PurgeClosed(ctx context.Context, before time.Time) (int, error) {
	const closed = `state = 'stopped' AND stopped_at < ? AND events_purged_at IS NULL`
	var purged int
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM chat_events WHERE session_id IN (
				SELECT id FROM chat_sessions WHERE `+closed+`)`,
			micros(before)); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE chat_sessions SET events_purged_at = ? WHERE `+closed,
			micros(now()), micros(before))
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		purged = int(n)
		return err
	})
	return purged, err
}

// StoppedAmong returns the stopped sessions among ids pinned to the runner.
func (r *chats) StoppedAmong(
	ctx context.Context,
	runnerID uuid.UUID,
	ids []uuid.UUID,
) ([]models.ChatSession, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := append([]any{runnerID}, uuidArgs(ids)...)
	query := `SELECT ` + //nolint:gosec // placeholders
		chatColumns + ` FROM chat_sessions
		WHERE runner_id = ? AND state = 'stopped'
		AND id IN (` + placeholders(len(ids)) + `)`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return collectChats(rows)
}

// clip cuts s to at most n characters.
func clip(s string, n int) string {
	if runes := []rune(s); len(runes) > n {
		return string(runes[:n])
	}
	return s
}
