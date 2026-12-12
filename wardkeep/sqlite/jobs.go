package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/storage"
)

type jobs struct {
	db *sql.DB
}

// unsaidLimitHold is how long a limit with no stated reset holds after its job ended.
const unsaidLimitHold = time.Hour

const jobColumns = `id, COALESCE(task_id, ''), COALESCE(repo_id, ''), harness, prompt,
	status, branch, session_id, outcome, created_by, created_at, started_at,
	last_check_in, finished_at, pr_url, runner_id, pr_state, pr_ci, pr_review,
	parent_job_id, model, limited, limit_resets_at,
	COALESCE((SELECT number FROM tasks WHERE id = task_id), 0), routine, kind,
	finished_harness, finished_model, alert_key, alert_context, slack_channel,
	slack_thread_ts`

// nullUUID stores uuid.Nil as NULL.
func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func parseUUID(s string) uuid.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil
	}
	return id
}

func scanJob(row rowScanner) (*models.Job, error) {
	var j models.Job
	var taskID, repoID string
	var created int64
	var started, checkIn, finished, resets sql.NullInt64
	err := row.Scan(&j.ID, &taskID, &repoID, &j.Harness, &j.Prompt, &j.Status,
		&j.Branch, &j.SessionID, &j.Outcome, &j.CreatedBy, &created, &started,
		&checkIn, &finished, &j.PRURL, &j.RunnerID, &j.PRState, &j.PRCI,
		&j.PRReview, &j.ParentJobID, &j.Model, &j.Limited, &resets, &j.TaskNumber,
		&j.Routine, &j.Kind, &j.FinishedHarness, &j.FinishedModel, &j.AlertKey,
		&j.AlertContext, &j.SlackChannel, &j.SlackThreadTS)
	if err != nil {
		return nil, storageErr(err)
	}
	j.TaskID, j.RepoID = parseUUID(taskID), parseUUID(repoID)
	j.CreatedAt = fromMicros(created)
	j.StartedAt, j.LastCheckIn = timePtr(started), timePtr(checkIn)
	j.FinishedAt, j.LimitResetsAt = timePtr(finished), timePtr(resets)
	return &j, nil
}

func collectJobs(rows *sql.Rows) ([]models.Job, error) {
	defer rows.Close()
	out := []models.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *j)
	}
	return out, rows.Err()
}

func (r *jobs) list(
	ctx context.Context,
	query string,
	args ...any,
) ([]models.Job, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

// Create queues a job, which has no harness or model until a runner claims it.
func (r *jobs) Create(ctx context.Context, j models.Job) (*models.Job, error) {
	return scanJob(r.db.QueryRowContext(ctx, `
		INSERT INTO jobs (id, task_id, repo_id, prompt, branch, created_by,
			parent_job_id, routine, alert_key, alert_context, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING `+jobColumns,
		uuid.New(), nullUUID(j.TaskID), nullUUID(j.RepoID), j.Prompt, j.Branch,
		j.CreatedBy, j.ParentJobID, j.Routine, j.AlertKey, j.AlertContext,
		micros(now())))
}

// SetSlackThread records the Slack message an alert's progress is replied under.
func (r *jobs) SetSlackThread(
	ctx context.Context,
	id uuid.UUID,
	channel, ts string,
) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET slack_channel = ?, slack_thread_ts = ? WHERE id = ?`,
		channel, ts, id)
	if err != nil {
		return err
	}
	return needRow(res)
}

// Get returns one job.
func (r *jobs) Get(ctx context.Context, id uuid.UUID) (*models.Job, error) {
	return scanJob(r.db.QueryRowContext(ctx,
		`SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
}

// ByTask returns a task's jobs, newest first.
func (r *jobs) ByTask(ctx context.Context, taskID uuid.UUID) ([]models.Job, error) {
	return r.list(ctx, `
		SELECT `+jobColumns+` FROM jobs
		WHERE task_id = ? ORDER BY created_at DESC, id`, taskID)
}

// Claim starts the oldest queued job unless the runner already runs maxJobs; both
// are not found. The job takes the harness and model the runner runs on, and with
// skipClaude a Claude Code runner finds none.
func (r *jobs) Claim(
	ctx context.Context,
	runnerID uuid.UUID,
	maxJobs int,
	harness models.Harness,
	model string,
	skipClaude bool,
) (*models.Job, error) {
	if skipClaude && harness == models.HarnessClaudeCode {
		return nil, storage.ErrNotFound
	}
	var job *models.Job
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		var running int
		if err := tx.QueryRowContext(ctx, `
			SELECT count(*) FROM jobs WHERE status = 'running' AND runner_id = ?`,
			runnerID).Scan(&running); err != nil {
			return err
		}
		if running >= maxJobs {
			return storage.ErrNotFound
		}
		at := micros(now())
		var err error
		job, err = scanJob(tx.QueryRowContext(ctx, `
			UPDATE jobs SET status = 'running', started_at = ?, last_check_in = ?,
				runner_id = ?, harness = ?, model = ?
			WHERE id = (
				SELECT j.id FROM jobs j WHERE j.status = 'queued'
					AND EXISTS (
						SELECT 1 FROM repos rp, runners rn
						WHERE rp.id = j.repo_id AND rp.archived_at IS NULL AND rn.id = ?
							AND (rn.repos IS NULL OR EXISTS (
								SELECT 1 FROM json_each(rn.repos)
								WHERE lower(value) = lower(rp.owner || '/' || rp.name)))
					)
					AND NOT EXISTS (
						SELECT 1 FROM tasks t WHERE t.id = j.task_id
							AND t.runner_id IS NOT NULL AND t.runner_id <> ?
					)
				ORDER BY (j.created_by IN (?, ?) OR j.routine = ?) DESC,
					(j.created_by = 'system:github') DESC, j.created_at, j.id
				LIMIT 1
			)
			RETURNING `+jobColumns, at, at, runnerID, harness, model, runnerID,
			runnerID, models.ConflictAuthor, models.LimitRequeueAuthor,
			models.RedPRRoutine))
		return err
	})
	if err != nil {
		return nil, err
	}
	return job, nil
}

// OldestQueued returns the job that has waited longest for a runner.
func (r *jobs) OldestQueued(ctx context.Context) (*models.Job, error) {
	return scanJob(r.db.QueryRowContext(ctx, `
		SELECT `+jobColumns+` FROM jobs WHERE status = 'queued'
		ORDER BY created_at, id LIMIT 1`))
}

// CountQueued is how many jobs wait for a runner.
func (r *jobs) CountQueued(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT count(*) FROM jobs WHERE status = 'queued'`).Scan(&n)
	return n, err
}

// AnyRunning reports whether any job is running.
func (r *jobs) AnyRunning(ctx context.Context) (bool, error) {
	var running bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM jobs WHERE status = 'running')`).Scan(&running)
	return running, err
}

// CheckIn records that a running job is alive and keeps its session id. A job that
// isn't running is not found, which tells the runner to stop.
func (r *jobs) CheckIn(ctx context.Context, id uuid.UUID, sessionID string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET last_check_in = ?,
			session_id = COALESCE(NULLIF(?, ''), session_id)
		WHERE id = ? AND status = 'running'`, micros(now()), sessionID, id)
	if err != nil {
		return err
	}
	return needRow(res)
}

// Complete finishes a running job, for the runner that claimed it (or any runner,
// if the job was claimed before runners were recorded). A job that is no longer
// running or is another runner's is not found.
func (r *jobs) Complete(
	ctx context.Context,
	id uuid.UUID,
	status models.JobStatus,
	outcome, sessionID, prURL string,
	runnerID uuid.UUID,
	limited bool,
	limitResetsAt *time.Time,
) (*models.Job, error) {
	return scanJob(r.db.QueryRowContext(ctx, `
		UPDATE jobs SET status = ?, outcome = ?, finished_at = ?,
			session_id = COALESCE(NULLIF(?, ''), session_id),
			pr_url = ?, limited = ?, limit_resets_at = ?
		WHERE id = ? AND status = 'running'
			AND (runner_id IS NULL OR runner_id = ?)
		RETURNING `+jobColumns, status, outcome, micros(now()), sessionID, prURL,
		limited, nullMicros(limitResetsAt), id, runnerID))
}

// ActiveLimit is the latest time a limited job's limit lifts, among those still in
// force, or nil when none is. A limit whose reset time the CLI did not say is held
// for an hour after the job ended.
func (r *jobs) ActiveLimit(ctx context.Context) (*time.Time, error) {
	var until sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT max(until) FROM (
			SELECT COALESCE(limit_resets_at, finished_at + ?) AS until
			FROM jobs WHERE limited
		) WHERE until > ?`, unsaidLimitHold.Microseconds(), micros(now()),
	).Scan(&until)
	if err != nil {
		return nil, err
	}
	return timePtr(until), nil
}

// CancelForTask ends the task's queued or running job (a task has at most one).
func (r *jobs) CancelForTask(
	ctx context.Context,
	taskID uuid.UUID,
) (*models.Job, error) {
	return scanJob(r.db.QueryRowContext(ctx, `
		UPDATE jobs SET status = 'cancelled', finished_at = ?,
			outcome = CASE WHEN outcome = '' THEN 'Stopped from the board.'
				ELSE outcome END
		WHERE task_id = ? AND status IN ('queued', 'running')
		RETURNING `+jobColumns, micros(now()), taskID))
}

// ExpirePinned cancels the queued jobs of tasks pinned to a runner that has been
// silent or revoked since cutoff, among those queued since before it, and returns
// them.
func (r *jobs) ExpirePinned(
	ctx context.Context,
	cutoff time.Time,
) ([]models.Job, error) {
	return r.list(ctx, `
		UPDATE jobs SET status = 'cancelled', finished_at = ?,
			outcome = 'The runner holding the task''s branch is gone.'
		WHERE status = 'queued' AND created_at < ? AND id IN (
			SELECT j.id FROM jobs j
				JOIN tasks t ON t.id = j.task_id
				JOIN runners rn ON rn.id = t.runner_id
			WHERE rn.revoked_at IS NOT NULL OR rn.last_seen IS NULL
				OR rn.last_seen < ?)
		RETURNING `+jobColumns, micros(now()), micros(cutoff), micros(cutoff))
}

// ExpireLost marks every running job that hasn't checked in since cutoff as lost
// and returns them.
func (r *jobs) ExpireLost(ctx context.Context, cutoff time.Time) ([]models.Job, error) {
	return r.list(ctx, `
		UPDATE jobs SET status = 'lost', finished_at = ?,
			outcome = CASE WHEN outcome = '' THEN
				'The runner stopped checking in, so the job was marked lost.'
				ELSE outcome END
		WHERE status = 'running' AND last_check_in < ?
		RETURNING `+jobColumns, micros(now()), micros(cutoff))
}

// Running returns which of the jobs are running.
func (r *jobs) Running(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	if len(ids) == 0 {
		return out, nil
	}
	query := "SELECT id FROM jobs WHERE status = 'running' " + //nolint:gosec // ?s
		"AND id IN (" + placeholders(len(ids)) + ")"
	rows, err := r.db.QueryContext(ctx, query, uuidArgs(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// WithOpenPullRequest lists jobs whose pull request is not over, the ones read
// longest ago first.
func (r *jobs) WithOpenPullRequest(
	ctx context.Context,
	limit int,
) ([]models.Job, error) {
	return r.list(ctx, `
		SELECT `+jobColumns+` FROM jobs
		WHERE pr_url <> '' AND pr_state NOT IN ('merged', 'closed')
		ORDER BY pr_checked_at NULLS FIRST, created_at LIMIT ?`, limit)
}

// WithPullRequest returns which of the given tasks have a job that opened a pull
// request.
func (r *jobs) WithPullRequest(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	query := "SELECT DISTINCT task_id FROM jobs " + //nolint:gosec // ?s
		"WHERE pr_url <> '' AND task_id IN (" + placeholders(len(ids)) + ")"
	rows, err := r.db.QueryContext(ctx, query, uuidArgs(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// MarkPullRequestPolled notes that the poller tried the job, so one that keeps
// failing takes its turn at the back.
func (r *jobs) MarkPullRequestPolled(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE jobs SET pr_checked_at = ? WHERE id = ?`, micros(now()), id)
	return err
}

// SetPullRequestStatus records what the poller read.
func (r *jobs) SetPullRequestStatus(
	ctx context.Context,
	id uuid.UUID,
	state, ci, review string,
) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE jobs
		SET pr_state = ?, pr_ci = ?, pr_review = ?, pr_checked_at = ?,
			first_pr_ci = COALESCE(first_pr_ci,
				CASE WHEN ? IN ('passing', 'failing') THEN ? END)
		WHERE id = ?`, state, ci, review, micros(now()), ci, ci, id)
	return storageErr(err)
}

// LastForRoutine returns the routine's newest job; none is not found.
func (r *jobs) LastForRoutine(
	ctx context.Context,
	routine string,
) (*models.Job, error) {
	return scanJob(r.db.QueryRowContext(ctx, `
		SELECT `+jobColumns+` FROM jobs WHERE routine = ?
		ORDER BY created_at DESC, id LIMIT 1`, routine))
}

// CancelRoutine ends the routine's queued or running job (it has at most one).
func (r *jobs) CancelRoutine(ctx context.Context, routine string) (*models.Job, error) {
	return scanJob(r.db.QueryRowContext(ctx, `
		UPDATE jobs SET status = 'cancelled', finished_at = ?
		WHERE routine = ? AND status IN ('queued', 'running')
		RETURNING `+jobColumns, micros(now()), routine))
}

// RecordFinishedBy stores what finished a job that continued on the fallback, for
// the runner that ran it, once the job is over.
func (r *jobs) RecordFinishedBy(
	ctx context.Context,
	id, runnerID uuid.UUID,
	harness models.Harness,
	model string,
) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET finished_harness = ?, finished_model = ?
		WHERE id = ? AND status NOT IN ('queued', 'running') AND runner_id = ?`,
		harness, model, id, runnerID)
	if err != nil {
		return err
	}
	return needRow(res)
}

// RecordTimings stores a finished job's phase times, for the runner that ran it,
// once (a repeated report is not found).
func (r *jobs) RecordTimings(
	ctx context.Context,
	id, runnerID uuid.UUID,
	t models.JobTimings,
) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET
			agent_seconds = ?, publish_seconds = ?, ci_seconds = ?,
			merge_seconds = ?, total_seconds = ?, gate_retries = ?,
			push_retries = ?, ci_retries = ?, gates_seconds = ?
		WHERE id = ? AND status NOT IN ('queued', 'running')
			AND runner_id = ? AND total_seconds IS NULL`,
		t.Agent, t.Publish, t.CI, t.Merge, t.Total, t.GateRetries, t.PushRetries,
		t.CIRetries, t.Gates, id, runnerID)
	if err != nil {
		return err
	}
	return needRow(res)
}

// SucceededSince lists the succeeded task jobs of a repo that started after since,
// oldest first.
func (r *jobs) SucceededSince(
	ctx context.Context,
	repoID uuid.UUID,
	since time.Time,
) ([]models.Job, error) {
	return r.list(ctx, `
		SELECT `+jobColumns+` FROM jobs
		WHERE repo_id = ? AND kind = 'task' AND status = 'succeeded'
			AND task_id IS NOT NULL AND started_at > ?
		ORDER BY started_at LIMIT 20`, repoID, micros(since))
}

// FailedSince lists the failed or lost task jobs (no routines, no chats) created
// since the cutoff, newest first, at most limit of them.
func (r *jobs) FailedSince(
	ctx context.Context,
	since time.Time,
	limit int,
) ([]models.Job, error) {
	return r.list(ctx, `
		SELECT `+jobColumns+` FROM jobs
		WHERE kind = 'task' AND routine = '' AND status IN ('failed', 'lost')
			AND created_at >= ?
		ORDER BY created_at DESC, id LIMIT ?`, micros(since), limit)
}

// RecentJobs returns the jobs created since the cutoff, newest first, at most
// limit of them.
func (s *Store) RecentJobs(
	ctx context.Context,
	since time.Time,
	limit int,
) ([]models.Job, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+jobColumns+` FROM jobs WHERE created_at >= ?
		ORDER BY created_at DESC, id LIMIT ?`, micros(since), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Job{}
	for rows.Next() {
		job, scanErr := scanJob(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *job)
	}
	return out, rows.Err()
}
