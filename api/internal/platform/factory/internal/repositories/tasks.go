package repositories

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/wardkeep/models"
)

// prFields is how many values prColumn holds.
// pickupAuthor attributes the comments auto pickup leaves on a task it passes over.
const pickupAuthor = "system:auto-pickup"

const prFields = 5

type TasksRepository struct {
	db postgres.DB
}

type rowScanner interface {
	Scan(dest ...any) error
}

// prColumn is the task's pull request that is still open, else its newest, among
// those its jobs opened and those linking it in their body, as
// {url, state, ci, review, mergeable}; null when it has none.
const prColumn = `(SELECT ARRAY[u.url, u.state, u.ci, u.review, u.mergeable] FROM (
		SELECT j.pr_url AS url, j.pr_state AS state, j.pr_ci AS ci,
			j.pr_review AS review, j.created_at AS ts,
			COALESCE((SELECT m.mergeable FROM factory.linked_pull_requests m
				WHERE m.url = j.pr_url LIMIT 1), '') AS mergeable
		FROM factory.jobs j WHERE j.task_id = t.id AND j.pr_url <> ''
		UNION ALL
		SELECT l.url, l.state, l.ci, l.review, l.checked_at, l.mergeable
		FROM factory.linked_pull_requests l WHERE l.task_id = t.id) u
		ORDER BY (u.state = 'open') DESC, u.ts DESC, u.url LIMIT 1)`

// signalsColumn is the task's source event signals, as a jsonb array.
const signalsColumn = `(SELECT COALESCE(jsonb_agg(
		to_jsonb(s) - 'id' - 'task_id' - 'created_at' - 'updated_at'
		ORDER BY s.source, s.external_id), '[]'::jsonb)
	FROM factory.task_signals s WHERE s.task_id = t.id)`

// listColumns leaves out body: list rows never carry the wide column.
const listColumns = `id, number, repo_id, title, '', status, priority, labels,
	created_by, created_at, updated_at,
	(SELECT count(*) FROM factory.task_comments c WHERE c.task_id = t.id),
	` + prColumn + `,
	ready_body IS NOT NULL, pickup_blocked, merge_sha,
	(SELECT to_jsonb(w) - 'task_id' FROM factory.task_wait w
		WHERE w.task_id = t.id),
	` + signalsColumn

const getColumns = `id, number, repo_id, title, body, status, priority, labels,
	created_by, created_at, updated_at,
	(SELECT count(*) FROM factory.task_comments c WHERE c.task_id = t.id),
	` + prColumn + `,
	ready_body IS NOT NULL, pickup_blocked, merge_sha,
	(SELECT to_jsonb(w) - 'task_id' FROM factory.task_wait w
		WHERE w.task_id = t.id),
	` + signalsColumn

func scanTask(row rowScanner) (*models.Task, error) {
	var t models.Task
	var pr []string
	var wait []byte
	var signals []byte
	err := row.Scan(
		&t.ID, &t.Number, &t.RepoID, &t.Title, &t.Body, &t.Status, &t.Priority, &t.Labels,
		&t.CreatedBy, &t.CreatedAt, &t.UpdatedAt, &t.CommentCount, &pr,
		&t.PickupApproved, &t.PickupBlocked, &t.MergeSHA, &wait, &signals,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(pr) == prFields {
		t.PRURL, t.PRState, t.PRCI, t.PRReview = pr[0], pr[1], pr[2], pr[3]
		t.PRMergeable = pr[4]
	}
	if wait != nil {
		t.Wait = new(models.TaskWait)
		if err = json.Unmarshal(wait, t.Wait); err != nil {
			return nil, err
		}
	}
	if len(signals) > 0 {
		if err = json.Unmarshal(signals, &t.Signals); err != nil {
			return nil, err
		}
	}
	return &t, nil
}

// List returns tasks without their bodies, newest first. A non-empty query keeps
// only tasks whose title or body contains it, ignoring case: the match runs in
// SQL so bodies needn't be loaded.
func (r *TasksRepository) List(
	ctx context.Context,
	query string,
) ([]models.Task, error) {
	return r.Find(ctx, models.TaskFilter{
		Query: query, Status: "", RepoID: nil, Label: "", Signal: "",
	})
}

// Find is List narrowed by every non-empty field of the filter.
func (r *TasksRepository) Find(
	ctx context.Context,
	f models.TaskFilter,
) ([]models.Task, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+listColumns+`
		FROM factory.tasks t
		WHERE ($1 = '' OR position(lower($1) in lower(t.title || E'\n' || t.body)) > 0)
			AND ($2::text = '' OR t.status::text = $2::text)
			AND ($3::uuid IS NULL OR t.repo_id = $3::uuid)
			AND ($4 = '' OR EXISTS (
				SELECT 1 FROM unnest(t.labels) l WHERE lower(l) = lower($4)))
			AND ($5 = '' OR EXISTS (
				SELECT 1 FROM factory.task_signals s WHERE s.task_id = t.id AND (
					lower(s.source) = lower($5)
					OR lower(s.external_id) = lower($5)
					OR lower(s.source || ':' || s.external_id) = lower($5)
					OR lower(s.source || '#' || s.external_id) = lower($5))))
		ORDER BY updated_at DESC, id`,
		f.Query, string(f.Status), f.RepoID, f.Label, f.Signal)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Task{}
	for rows.Next() {
		t, scanErr := scanTask(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// Statuses returns the status of each of the given tasks that exists.
func (r *TasksRepository) Statuses(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]models.Status, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, status FROM factory.tasks WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[uuid.UUID]models.Status, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var status models.Status
		if err = rows.Scan(&id, &status); err != nil {
			return nil, err
		}
		out[id] = status
	}
	return out, rows.Err()
}

func (r *TasksRepository) Get(ctx context.Context, id uuid.UUID) (*models.Task, error) {
	return scanTask(r.db.QueryRow(ctx, `
		SELECT `+getColumns+` FROM factory.tasks t WHERE id = $1`, id))
}

// ByKeys loads the tasks with the given keys or numbers in one query.
func (r *TasksRepository) ByKeys(
	ctx context.Context,
	ids []uuid.UUID,
	numbers []int64,
) ([]models.Task, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+getColumns+` FROM factory.tasks t
		WHERE id = ANY($1) OR number = ANY($2)`, ids, numbers)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	out := []models.Task{}
	for rows.Next() {
		t, scanErr := scanTask(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *t)
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}

// Resolve turns a task reference ("T-142", "142" or a legacy UUID) into its key.
func (r *TasksRepository) Resolve(ctx context.Context, ref string) (uuid.UUID, error) {
	if id, err := uuid.Parse(ref); err == nil {
		return id, nil
	}
	number, ok := models.ParseTaskRef(ref)
	if !ok {
		return uuid.Nil, models.ErrInvalidTaskRef
	}
	return r.IDByNumber(ctx, number)
}

// IDByNumber is the key of the task with the given human-readable number.
func (r *TasksRepository) IDByNumber(
	ctx context.Context,
	number int64,
) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx,
		`SELECT id FROM factory.tasks WHERE number = $1`, number).Scan(&id)
	if err != nil {
		return uuid.Nil, postgres.PgxErrorToHTTPError(err)
	}
	return id, nil
}

// Create inserts a task in Backlog.
func (r *TasksRepository) Create(
	ctx context.Context,
	t models.Task,
	actor models.Actor,
) (*models.Task, error) {
	created, err := scanTask(r.db.QueryRow(ctx, `
		WITH t AS (
			INSERT INTO factory.tasks
				(repo_id, title, body, priority, labels, created_by,
				 body_edited_by, body_edited_channel, status, ready_title, ready_body)
			VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $8,
				CASE WHEN $8 = 'ready' THEN $2 END, CASE WHEN $8 = 'ready' THEN $3 END)
			RETURNING *
		)
		SELECT `+getColumns+` FROM t`,
		t.RepoID, t.Title, t.Body, t.Priority, t.Labels, actor.String(),
		actor.Channel(), cmp.Or(t.Status, models.StatusBacklog),
	))
	if err != nil {
		return nil, err
	}
	if err = r.observeSignals(ctx, created.ID, created.Title, created.Body); err != nil {
		return nil, err
	}
	return created, nil
}

// Update replaces title, body, priority and labels. The body's editor is
// recorded only when the body changes.
func (r *TasksRepository) Update(
	ctx context.Context,
	t models.Task,
	actor models.Actor,
) (*models.Task, error) {
	updated, err := scanTask(r.db.QueryRow(ctx, `
		WITH t AS (
			UPDATE factory.tasks SET
				title = $2,
				priority = $4,
				labels = $5,
				body_edited_by = CASE WHEN body IS DISTINCT FROM $3
					THEN $6 ELSE body_edited_by END,
				body_edited_channel = CASE WHEN body IS DISTINCT FROM $3
					THEN $7 ELSE body_edited_channel END,
				ready_title = CASE WHEN status = 'ready' AND (
					CASE WHEN body IS DISTINCT FROM $3 THEN $7
						ELSE body_edited_channel END
				) = 'browser' THEN $2 ELSE ready_title END,
				ready_body = CASE WHEN status = 'ready' AND (
					CASE WHEN body IS DISTINCT FROM $3 THEN $7
						ELSE body_edited_channel END
				) = 'browser' THEN $3 ELSE ready_body END,
				body = $3,
				updated_at = now()
			WHERE id = $1
			RETURNING *
		)
		SELECT `+getColumns+` FROM t`,
		t.ID, t.Title, t.Body, t.Priority, t.Labels, actor.String(),
		actor.Channel(),
	))
	if err != nil {
		return nil, err
	}
	if err = r.observeSignals(ctx, updated.ID, updated.Title, updated.Body); err != nil {
		return nil, err
	}
	return updated, nil
}

// SetReporter records the user whose report filed the task.
func (r *TasksRepository) SetReporter(
	ctx context.Context,
	id uuid.UUID,
	userID string,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE factory.tasks SET reporter_id = $2 WHERE id = $1`, id, userID)
	return err
}

// SetRunner pins the task to the runner that holds its local branch.
func (r *TasksRepository) SetRunner(
	ctx context.Context,
	id, runnerID uuid.UUID,
	branch string,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE factory.tasks SET runner_id = $2, runner_branch = $3 WHERE id = $1`,
		id, runnerID, branch)
	return err
}

// Pin is the runner a task is pinned to and its local branch; uuid.Nil and "" for a
// task that is not pinned.
func (r *TasksRepository) Pin(
	ctx context.Context,
	id uuid.UUID,
) (uuid.UUID, string, error) {
	var runnerID uuid.UUID
	var branch string
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(runner_id, '00000000-0000-0000-0000-000000000000'),
			runner_branch FROM factory.tasks WHERE id = $1`, id).Scan(&runnerID, &branch)
	if err != nil {
		return uuid.Nil, "", postgres.PgxErrorToHTTPError(err)
	}
	return runnerID, branch, nil
}

// ClaimReporterNotice marks the reporter of a Done task as told and returns
// them. Only the first call for a task claims; none is reported for a task with
// no reporter, one not Done, or one already claimed.
func (r *TasksRepository) ClaimReporterNotice(
	ctx context.Context,
	id uuid.UUID,
) (string, bool, error) {
	var reporter string
	err := r.db.QueryRow(ctx, `
		UPDATE factory.tasks SET reporter_notified_at = now()
		WHERE id = $1 AND status = 'done' AND reporter_id IS NOT NULL
			AND reporter_notified_at IS NULL
		RETURNING reporter_id`, id).Scan(&reporter)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return reporter, err == nil, err
}

func (r *TasksRepository) Move(
	ctx context.Context,
	id uuid.UUID,
	status models.Status,
) (*models.Task, error) {
	return scanTask(r.db.QueryRow(ctx, `
		WITH t AS (
			UPDATE factory.tasks SET status = $2, updated_at = now(),
				ready_title = CASE WHEN $2 = 'ready' THEN title END,
				ready_body = CASE WHEN $2 = 'ready' THEN body END,
				-- Retry pickup is a fresh Ready move: clear the block reason when the
				-- task is opened for work again or returned to Backlog.
				pickup_blocked = CASE WHEN $2 IN ('ready', 'backlog')
					THEN '' ELSE pickup_blocked END
			WHERE id = $1
			RETURNING *
		)
		SELECT `+getColumns+` FROM t`, id, status))
}

// ClearWait ends a task's wait; none is a no-op.
func (r *TasksRepository) ClearWait(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM factory.task_wait WHERE task_id = $1`, id)
	return postgres.PgxErrorToHTTPError(err)
}

// SetWait records why a task waits, replacing an earlier wait.
func (r *TasksRepository) SetWait(
	ctx context.Context,
	id uuid.UUID,
	w models.WaitParams,
	actor models.Actor,
) error {
	numbers := w.TaskNumbers
	if numbers == nil {
		numbers = []int64{}
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO factory.task_wait
			(task_id, kind, task_numbers, text, review_at, set_by, pr_url, branch,
				head_sha, resume_count, parked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (task_id) DO UPDATE SET kind = $2, task_numbers = $3,
			text = $4, review_at = $5, set_by = $6, pr_url = $7, branch = $8,
			head_sha = $9, resume_count = $10, parked_at = $11, set_at = now()`,
		id, string(w.Kind), numbers, w.Text, w.ReviewAt, actor.String(),
		w.PRURL, w.Branch, w.HeadSHA, w.ResumeCount, w.ParkedAt)
	return postgres.PgxErrorToHTTPError(err)
}

// AllMerged reports whether every numbered task exists and is Done, in Testing
// or merged.
func (r *TasksRepository) AllMerged(
	ctx context.Context,
	numbers []int64,
) (bool, error) {
	var merged bool
	err := r.db.QueryRow(ctx, `
		SELECT count(*) = cardinality($1::bigint[])
			AND coalesce(bool_and(status IN ('done', 'testing') OR merge_sha <> ''),
				false)
		FROM factory.tasks WHERE number = ANY($1)`, numbers).Scan(&merged)
	return merged, postgres.PgxErrorToHTTPError(err)
}

// SetLabels replaces a task's labels without touching anything else.
func (r *TasksRepository) SetLabels(
	ctx context.Context,
	id uuid.UUID,
	labels []string,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE factory.tasks SET labels = $2, updated_at = now() WHERE id = $1`,
		id, labels)
	return err
}

// SetMergeSHA records the commit a task's pull request merged as.
func (r *TasksRepository) SetMergeSHA(
	ctx context.Context,
	id uuid.UUID,
	sha string,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE factory.tasks SET merge_sha = $2 WHERE id = $1`, id, sha)
	return err
}

// BlockPickup records why a Ready task can't be auto-picked up, so NextReady
// passes it by. It never changes the status: the task stays where it is.
func (r *TasksRepository) BlockPickup(
	ctx context.Context,
	id uuid.UUID,
	reason string,
) (*models.Task, error) {
	return scanTask(r.db.QueryRow(ctx, `
		WITH t AS (
			UPDATE factory.tasks SET pickup_blocked = $2, updated_at = now()
			WHERE id = $1
			RETURNING *
		)
		SELECT `+getColumns+` FROM t`, id, reason))
}

// setPickupBlock is BlockPickup without the row back, and it leaves the row and
// its updated_at alone when the reason is unchanged.
func (r *TasksRepository) setPickupBlock(
	ctx context.Context,
	id uuid.UUID,
	reason string,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE factory.tasks SET pickup_blocked = $2, updated_at = now()
		WHERE id = $1 AND pickup_blocked IS DISTINCT FROM $2`, id, reason)
	return postgres.PgxErrorToHTTPError(err)
}

// AddComment appends a comment and bumps the task's updated_at.
func (r *TasksRepository) AddComment(
	ctx context.Context,
	taskID uuid.UUID,
	author string,
	body string,
) (*models.Comment, error) {
	var c models.Comment
	err := r.db.QueryRow(ctx, `
		WITH touched AS (
			UPDATE factory.tasks SET updated_at = now() WHERE id = $1
			RETURNING id
		)
		INSERT INTO factory.task_comments (task_id, author, body)
		SELECT id, $2, $3 FROM touched
		RETURNING id, task_id, author, body, created_at`,
		taskID, author, body,
	).Scan(&c.ID, &c.TaskID, &c.Author, &c.Body, &c.CreatedAt)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if err = r.observeSignals(ctx, taskID, body); err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *TasksRepository) Comments(
	ctx context.Context,
	taskID uuid.UUID,
) ([]models.Comment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, task_id, author, body, created_at
		FROM factory.task_comments
		WHERE task_id = $1
		ORDER BY created_at, id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Comment{}
	for rows.Next() {
		var c models.Comment
		if err = rows.Scan(
			&c.ID, &c.TaskID, &c.Author, &c.Body, &c.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// repoBlock is the Ready task of a repo with auto pickup off.
type repoBlock struct {
	id   uuid.UUID
	repo string
}

// NoteAutoPickupOff comments once on each approved Ready task whose repo has auto
// pickup off, so it never waits silently. The skip prefix lets NextReady clear
// the block, and pick the task up, once auto pickup is on.
func (r *TasksRepository) NoteAutoPickupOff(ctx context.Context) error {
	rows, err := r.db.Query(ctx, `
		SELECT t.id, r.owner || '/' || r.name
		FROM factory.tasks t
		JOIN factory.repos r ON r.id = t.repo_id
		WHERE t.status = 'ready' AND NOT r.auto_pickup
			AND t.ready_body IS NOT NULL AND t.pickup_blocked = ''`)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	var found []repoBlock
	for rows.Next() {
		var b repoBlock
		if err = rows.Scan(&b.id, &b.repo); err != nil {
			rows.Close()
			return postgres.PgxErrorToHTTPError(err)
		}
		found = append(found, b)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	for _, b := range found {
		reason := "auto pickup is off for " + b.repo
		if _, err = r.AddComment(ctx, b.id, pickupAuthor, "Not picked up: "+reason+
			". Turn it on in the repo settings, or press Run."); err != nil {
			return err
		}
		if _, err = r.BlockPickup(ctx, b.id, skipPrefix+reason); err != nil {
			return err
		}
	}
	return nil
}

// NextReady is the oldest highest-priority Ready task of a repo that has auto pickup
// on, with its approved text. It finds none while the board is paused, a job is
// queued, or the running jobs fill the max_jobs slots of the online runners, so it
// is the only query a quiet claim needs. A repo with a lingering pull request that
// has no failed fix at its head is passed over; one given up on is ignored until
// its head changes. A task from before
// the Ready snapshots existed has no approved text and is skipped, as is one that
// pickupSkipReason rules out; that reason is stored in pickup_blocked and cleared
// once the task is clear again. None is not found.
func (r *TasksRepository) NextReady(
	ctx context.Context,
) (*models.PickupCandidate, error) {
	rows, err := r.db.Query(ctx, `
		SELECT t.id, t.number, t.repo_id, t.ready_title, t.ready_body, t.labels,
			t.pickup_blocked, r.owner || '/' || r.name
		FROM factory.tasks t
		JOIN factory.repos r ON r.id = t.repo_id
		WHERE t.status = 'ready' AND r.auto_pickup AND r.archived_at IS NULL
			AND t.ready_body IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM factory.task_wait w WHERE w.task_id = t.id)
			AND (t.pickup_blocked = '' OR t.pickup_blocked LIKE $1 || '%')
			AND NOT COALESCE(
				(SELECT pickup_paused FROM factory.board_settings -- single-row
				), false
			)
			AND NOT EXISTS (SELECT 1 FROM factory.jobs j WHERE j.status = 'queued')
			AND NOT EXISTS (
				SELECT 1 FROM factory.lingering_pull_requests l
				WHERE l.repo_id = t.repo_id AND l.lingering
					AND l.failed_head_sha <> l.head_sha
			)
			AND (SELECT count(*) FROM factory.jobs j WHERE j.status = 'running') < (
				SELECT COALESCE(sum(max_jobs), 0) FROM factory.runners
				WHERE paired_at IS NOT NULL AND revoked_at IS NULL
					AND last_seen > now() - make_interval(secs => $2)
			)
		ORDER BY t.priority, t.created_at, t.id`, skipPrefix,
		models.OnlineWindow.Seconds())
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var cands []readyRow
	for rows.Next() {
		var x readyRow
		if err = rows.Scan(&x.c.TaskID, &x.c.Number, &x.c.RepoID, &x.c.Title,
			&x.c.Body, &x.labels, &x.blocked, &x.repo); err != nil {
			rows.Close()
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		cands = append(cands, x)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	rowsIn := make([]pickupRow, len(cands))
	for i, x := range cands {
		rowsIn[i] = pickupRow{x.c.TaskID, x.c.Number, x.labels, x.c.Body}
	}
	reasons, err := r.pickupSkipReasons(ctx, rowsIn)
	if err != nil {
		return nil, err
	}

	for i := range cands {
		x := cands[i]
		skip, vetErr := r.vet(ctx, x, reasons[x.c.TaskID])
		if vetErr != nil {
			return nil, vetErr
		}
		if skip {
			continue
		}
		if x.blocked != "" {
			if _, err = r.BlockPickup(ctx, x.c.TaskID, ""); err != nil {
				return nil, err
			}
		}
		c := x.c
		return &c, nil
	}
	return nil, postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
}

// readyRow is a Ready task NextReady is still vetting.
type readyRow struct {
	c       models.PickupCandidate
	labels  []string
	blocked string
	repo    string
}

// vet reports whether auto pickup must pass the task by, recording why.
func (r *TasksRepository) vet(
	ctx context.Context,
	x readyRow,
	reason string,
) (bool, error) {
	if reason != "" {
		if x.blocked != skipPrefix+reason {
			if err := r.noteStuckDependencies(ctx, x.c); err != nil {
				return true, err
			}
		}
		return true, r.setPickupBlock(ctx, x.c.TaskID, skipPrefix+reason)
	}
	noRunner, err := r.noRunnerReason(ctx, x.c.TaskID, x.repo, x.blocked)
	return noRunner != "", err
}

// noRunnerReason blocks a task whose repo no online runner allows, with a comment
// the first time, and returns the block; "" when some runner allows the repo.
func (r *TasksRepository) noRunnerReason(
	ctx context.Context,
	id uuid.UUID,
	repo, blocked string,
) (string, error) {
	ok, err := repoAllowed(ctx, r.db, repo)
	if err != nil || ok {
		return "", err
	}
	reason := skipPrefix + "no runner allows " + repo
	if blocked == reason {
		return reason, nil
	}
	body := "Not picked up: No runner allows " + repo + ". Allow it on the Mac with " +
		"`factory-runner config repos add " + repo + "`."
	if _, err = r.AddComment(ctx, id, pickupAuthor, body); err != nil {
		return "", err
	}
	return reason, r.setPickupBlock(ctx, id, reason)
}

// noteStuckDependencies comments on a Ready task naming each task it depends on
// that sits in Backlog or Needs you, where nothing runs it, so the block is seen.
func (r *TasksRepository) noteStuckDependencies(
	ctx context.Context,
	c models.PickupCandidate,
) error {
	deps, _, _ := pickupRefs(c.Body)
	if len(deps) == 0 {
		return nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT number, status FROM factory.tasks
		WHERE number = ANY($1) AND status IN ('backlog', 'needs_you')
			AND merge_sha = ''
		ORDER BY number`, deps)
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	var stuck []string
	for rows.Next() {
		var n int64
		var status string
		if err = rows.Scan(&n, &status); err != nil {
			rows.Close()
			return postgres.PgxErrorToHTTPError(err)
		}
		stuck = append(stuck, fmt.Sprintf("T-%d (%s)", n, status))
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if len(stuck) == 0 {
		return nil
	}
	_, err = r.AddComment(ctx, c.TaskID, pickupAuthor, "Not picked up: it depends on "+
		strings.Join(stuck, ", ")+", where nothing runs it. Move it to Ready, or "+
		"drop the dependency.")
	return err
}
