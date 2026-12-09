package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
	"tools.xdoubleu.com/wardkeep/storage"
)

// pickupAuthor attributes the comments auto pickup leaves on a task it passes over.
const pickupAuthor = "system:auto-pickup"

// skipPrefix marks a pickup_blocked reason auto pickup set itself, so NextReady
// can clear it, unlike a repo-settings block that needs a fresh Ready move.
const skipPrefix = "Skipped by auto pickup: "

type tasks struct {
	db *sql.DB
}

// taskSelect reads a task with its comment count and wait; list rows leave out
// the body.
func taskSelect(withBody bool) string {
	body := "''"
	if withBody {
		body = "t.body"
	}
	return `SELECT t.id, t.number, t.repo_id, t.title, ` + body + `, t.status,
		t.priority, t.labels, t.created_by, t.created_at, t.updated_at,
		(SELECT count(*) FROM task_comments c WHERE c.task_id = t.id),
		t.ready_body IS NOT NULL, t.pickup_blocked, t.merge_sha,
		w.kind, w.task_numbers, w.text, w.review_at, w.set_by, w.set_at, w.pr_url,
		w.branch, w.head_sha, w.resume_count, w.parked_at
		FROM tasks t
		LEFT JOIN task_wait w ON w.task_id = t.id `
}

func scanTask(row rowScanner) (*models.Task, error) {
	var t models.Task
	var labels string
	var created, updated int64
	var kind, numbers, text, setBy, prURL, branch, head sql.NullString
	var reviewAt, setAt, parkedAt sql.NullInt64
	var resumes sql.NullInt64
	err := row.Scan(
		&t.ID, &t.Number, &t.RepoID, &t.Title, &t.Body, &t.Status, &t.Priority,
		&labels, &t.CreatedBy, &created, &updated, &t.CommentCount,
		&t.PickupApproved, &t.PickupBlocked, &t.MergeSHA,
		&kind, &numbers, &text, &reviewAt, &setBy, &setAt, &prURL, &branch, &head,
		&resumes, &parkedAt,
	)
	if err != nil {
		return nil, storageErr(err)
	}
	t.CreatedAt, t.UpdatedAt = fromMicros(created), fromMicros(updated)
	if err = json.Unmarshal([]byte(labels), &t.Labels); err != nil {
		return nil, err
	}
	if kind.Valid {
		w := &models.TaskWait{
			Kind:        models.WaitKind(kind.String),
			TaskNumbers: nil,
			Text:        text.String,
			ReviewAt:    timePtr(reviewAt),
			SetBy:       setBy.String,
			SetAt:       fromMicros(setAt.Int64),
			PRURL:       prURL.String,
			Branch:      branch.String,
			HeadSHA:     head.String,
			ResumeCount: int(resumes.Int64),
			ParkedAt:    timePtr(parkedAt),
		}
		if err = json.Unmarshal([]byte(numbers.String), &w.TaskNumbers); err != nil {
			return nil, err
		}
		t.Wait = w
	}
	return &t, nil
}

// loadSignals fills each task's source event signals.
func loadSignals(ctx context.Context, q queryer, ts []models.Task) error {
	if len(ts) == 0 {
		return nil
	}
	at := make(map[uuid.UUID]int, len(ts))
	args := make([]any, len(ts))
	for i := range ts {
		at[ts[i].ID] = i
		args[i] = ts[i].ID
	}
	rows, err := q.QueryContext(ctx, `
		SELECT task_id, source, external_id, url, state, closed_at, closed_reason
		FROM task_signals
		WHERE task_id IN (?`+strings.Repeat(",?", len(ts)-1)+`)
		ORDER BY source, external_id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var s models.TaskSignal
		var closedAt sql.NullInt64
		if err = rows.Scan(&id, &s.Source, &s.ExternalID, &s.URL, &s.State,
			&closedAt, &s.ClosedReason); err != nil {
			return err
		}
		s.ClosedAt = timePtr(closedAt)
		ts[at[id]].Signals = append(ts[at[id]].Signals, s)
	}
	return rows.Err()
}

func collect(ctx context.Context, q queryer, rows *sql.Rows) ([]models.Task, error) {
	defer rows.Close()
	out := []models.Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	if err := loadSignals(ctx, q, out); err != nil {
		return nil, err
	}
	return out, loadPullRequests(ctx, q, out)
}

// loadPullRequests fills each task's pull request: the one still open, else the
// newest, among those its jobs opened and those linking it in their body.
func loadPullRequests(ctx context.Context, q queryer, ts []models.Task) error {
	if len(ts) == 0 {
		return nil
	}
	at := make(map[uuid.UUID]int, len(ts))
	args := make([]any, len(ts))
	for i := range ts {
		at[ts[i].ID] = i
		args[i] = ts[i].ID
	}
	rows, err := q.QueryContext(ctx, `
		SELECT task_id, url, state, ci, review, mergeable FROM (
			SELECT task_id, url, state, ci, review, mergeable, row_number() OVER (
				PARTITION BY task_id
				ORDER BY (state = 'open') DESC, ts DESC, url) AS n
			FROM (
				SELECT j.task_id, j.pr_url AS url, j.pr_state AS state,
					j.pr_ci AS ci, j.pr_review AS review, j.created_at AS ts,
					COALESCE((SELECT m.mergeable FROM linked_pull_requests m
						WHERE m.url = j.pr_url LIMIT 1), '') AS mergeable
				FROM jobs j WHERE j.pr_url <> ''
				UNION ALL
				SELECT l.task_id, l.url, l.state, l.ci, l.review, l.checked_at,
					l.mergeable
				FROM linked_pull_requests l
			) WHERE task_id IN (`+placeholders(len(ts))+`)
		) WHERE n = 1`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var url, state, ci, review, mergeable string
		if err = rows.Scan(&id, &url, &state, &ci, &review, &mergeable); err != nil {
			return err
		}
		t := &ts[at[id]]
		t.PRURL, t.PRState, t.PRCI, t.PRReview, t.PRMergeable = url, state, ci, review,
			mergeable
	}
	return rows.Err()
}

func get(ctx context.Context, q queryer, id uuid.UUID) (*models.Task, error) {
	rows, err := q.QueryContext(ctx, taskSelect(true)+`WHERE t.id = ?`, id)
	if err != nil {
		return nil, err
	}
	ts, err := collect(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	if len(ts) == 0 {
		return nil, storage.ErrNotFound
	}
	return &ts[0], nil
}

func (r *tasks) Get(ctx context.Context, id uuid.UUID) (*models.Task, error) {
	return get(ctx, r.db, id)
}

// List returns tasks without their bodies, newest first.
func (r *tasks) List(ctx context.Context, query string) ([]models.Task, error) {
	return r.Find(ctx, models.TaskFilter{
		Query: query, Status: "", RepoID: nil, Label: "", Signal: "",
	})
}

// Find is List narrowed by every non-empty field of the filter.
func (r *tasks) Find(ctx context.Context, f models.TaskFilter) ([]models.Task, error) {
	var repoID any
	if f.RepoID != nil {
		repoID = *f.RepoID
	}
	rows, err := r.db.QueryContext(ctx, taskSelect(false)+`
		WHERE (? = '' OR instr(lower(t.title || char(10) || t.body), lower(?)) > 0)
			AND (? = '' OR t.status = ?)
			AND (? IS NULL OR t.repo_id = ?)
			AND (? = '' OR EXISTS (
				SELECT 1 FROM json_each(t.labels) WHERE lower(value) = lower(?)))
			AND (? = '' OR EXISTS (
				SELECT 1 FROM task_signals s WHERE s.task_id = t.id AND (
					lower(s.source) = lower(?)
					OR lower(s.external_id) = lower(?)
					OR lower(s.source || ':' || s.external_id) = lower(?)
					OR lower(s.source || '#' || s.external_id) = lower(?))))
		ORDER BY t.updated_at DESC, t.id`,
		f.Query, f.Query, string(f.Status), string(f.Status), repoID, repoID,
		f.Label, f.Label, f.Signal, f.Signal, f.Signal, f.Signal, f.Signal)
	if err != nil {
		return nil, err
	}
	return collect(ctx, r.db, rows)
}

// Statuses returns the status of each of the given tasks that exists.
func (r *tasks) Statuses(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]models.Status, error) {
	out := make(map[uuid.UUID]models.Status, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	query := "SELECT id, status FROM tasks WHERE id IN (" + //nolint:gosec // placeholders
		placeholders(len(ids)) + ")"
	rows, err := r.db.QueryContext(ctx, query, uuidArgs(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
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

// placeholders is n comma-separated query parameters.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func uuidArgs(ids []uuid.UUID) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

// ByKeys loads the tasks with the given keys or numbers in one query.
func (r *tasks) ByKeys(
	ctx context.Context,
	ids []uuid.UUID,
	numbers []int64,
) ([]models.Task, error) {
	if len(ids)+len(numbers) == 0 {
		return []models.Task{}, nil
	}
	var conds []string
	var args []any
	if len(ids) > 0 {
		conds = append(conds, "t.id IN (?"+strings.Repeat(",?", len(ids)-1)+")")
		args = append(args, uuidArgs(ids)...)
	}
	if len(numbers) > 0 {
		conds = append(conds, "t.number IN (?"+strings.Repeat(",?", len(numbers)-1)+")")
		for _, n := range numbers {
			args = append(args, n)
		}
	}
	rows, err := r.db.QueryContext(ctx,
		taskSelect(true)+`WHERE `+strings.Join(conds, " OR "), args...)
	if err != nil {
		return nil, err
	}
	return collect(ctx, r.db, rows)
}

// Resolve turns a task reference ("T-142", "142" or a legacy UUID) into its key.
func (r *tasks) Resolve(ctx context.Context, ref string) (uuid.UUID, error) {
	if id, err := uuid.Parse(ref); err == nil {
		return id, nil
	}
	number, ok := models.ParseTaskRef(ref)
	if !ok {
		return uuid.Nil, models.ErrInvalidTaskRef
	}
	var id uuid.UUID
	err := r.db.QueryRowContext(ctx,
		`SELECT id FROM tasks WHERE number = ?`, number).Scan(&id)
	return id, storageErr(err)
}

func encodeLabels(labels []string) (string, error) {
	if labels == nil {
		labels = []string{}
	}
	b, err := json.Marshal(labels)
	return string(b), err
}

// Create inserts a task in Backlog, or in the column it asks for.
func (r *tasks) Create(
	ctx context.Context,
	t models.Task,
	actor models.Actor,
) (*models.Task, error) {
	labels, err := encodeLabels(t.Labels)
	if err != nil {
		return nil, err
	}
	status := cmp.Or(t.Status, models.StatusBacklog)
	var readyTitle, readyBody any
	if status == models.StatusReady {
		readyTitle, readyBody = t.Title, t.Body
	}
	at := micros(now())
	var created *models.Task
	err = inTx(ctx, r.db, func(tx *sql.Tx) error {
		id := uuid.New()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO tasks
				(id, number, repo_id, title, body, status, priority, labels,
				 created_by, body_edited_by, body_edited_channel, ready_title,
				 ready_body, created_at, updated_at)
			VALUES (?, (SELECT COALESCE(MAX(number), 0) + 1 FROM tasks), ?, ?, ?, ?,
				?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, t.RepoID, t.Title, t.Body, string(status), string(t.Priority), labels,
			actor.String(), actor.String(), actor.Channel(), readyTitle, readyBody,
			at, at)
		if err != nil {
			return storageErr(err)
		}
		if err = observeSignals(ctx, tx, id, t.Title, t.Body); err != nil {
			return err
		}
		created, err = get(ctx, tx, id)
		return err
	})
	return created, err
}

// Update replaces title, body, priority and labels. The body's editor is
// recorded only when the body changes.
func (r *tasks) Update(
	ctx context.Context,
	t models.Task,
	actor models.Actor,
) (*models.Task, error) {
	labels, err := encodeLabels(t.Labels)
	if err != nil {
		return nil, err
	}
	var updated *models.Task
	err = inTx(ctx, r.db, func(tx *sql.Tx) error {
		res, execErr := tx.ExecContext(ctx, `
			UPDATE tasks SET
				title = ?1,
				priority = ?3,
				labels = ?4,
				body_edited_by = CASE WHEN body IS NOT ?2 THEN ?5 ELSE body_edited_by END,
				body_edited_channel = CASE WHEN body IS NOT ?2 THEN ?6
					ELSE body_edited_channel END,
				ready_title = CASE WHEN status = 'ready' AND (
					CASE WHEN body IS NOT ?2 THEN ?6 ELSE body_edited_channel END
				) = 'browser' THEN ?1 ELSE ready_title END,
				ready_body = CASE WHEN status = 'ready' AND (
					CASE WHEN body IS NOT ?2 THEN ?6 ELSE body_edited_channel END
				) = 'browser' THEN ?2 ELSE ready_body END,
				body = ?2,
				updated_at = ?7
			WHERE id = ?8`,
			t.Title, t.Body, string(t.Priority), labels, actor.String(),
			actor.Channel(), micros(now()), t.ID)
		if execErr != nil {
			return storageErr(execErr)
		}
		if err = needRow(res); err != nil {
			return err
		}
		if err = observeSignals(ctx, tx, t.ID, t.Title, t.Body); err != nil {
			return err
		}
		updated, err = get(ctx, tx, t.ID)
		return err
	})
	return updated, err
}

// needRow is not found when a write touched no row.
func needRow(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return storage.ErrNotFound
	}
	return nil
}

// observeSignals records the source events named in texts, keeping them open. A
// signal already recorded stays as it is, so a later close is not undone by a
// re-seen mention.
func observeSignals(
	ctx context.Context,
	q queryer,
	taskID uuid.UUID,
	texts ...string,
) error {
	seen := map[string]bool{}
	at := micros(now())
	for _, text := range texts {
		for _, ref := range models.ParseSourceRefs(text) {
			key := ref.Source + "\x00" + ref.ExternalID
			if seen[key] {
				continue
			}
			seen[key] = true
			_, err := q.ExecContext(ctx, `
				INSERT INTO task_signals
					(task_id, source, external_id, url, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT (task_id, source, external_id) DO UPDATE SET
					url = excluded.url,
					updated_at = excluded.updated_at
				WHERE excluded.url <> '' AND task_signals.url IS NOT excluded.url`,
				taskID, ref.Source, ref.ExternalID, ref.URL, at, at)
			if err != nil {
				return storageErr(err)
			}
		}
	}
	return nil
}

func (r *tasks) exec(ctx context.Context, query string, args ...any) error {
	_, err := r.db.ExecContext(ctx, query, args...)
	return storageErr(err)
}

// SetReporter records the user whose report filed the task.
func (r *tasks) SetReporter(ctx context.Context, id uuid.UUID, userID string) error {
	return r.exec(ctx, `UPDATE tasks SET reporter_id = ? WHERE id = ?`, userID, id)
}

// SetRunner pins the task to the runner that holds its local branch.
func (r *tasks) SetRunner(
	ctx context.Context,
	id, runnerID uuid.UUID,
	branch string,
) error {
	return r.exec(ctx,
		`UPDATE tasks SET runner_id = ?, runner_branch = ? WHERE id = ?`,
		runnerID, branch, id)
}

// Pin is the runner a task is pinned to and its local branch; uuid.Nil and ""
// for a task that is not pinned.
func (r *tasks) Pin(ctx context.Context, id uuid.UUID) (uuid.UUID, string, error) {
	var runner sql.NullString
	var branch string
	err := r.db.QueryRowContext(ctx,
		`SELECT runner_id, runner_branch FROM tasks WHERE id = ?`, id,
	).Scan(&runner, &branch)
	if err != nil {
		return uuid.Nil, "", storageErr(err)
	}
	if !runner.Valid {
		return uuid.Nil, branch, nil
	}
	runnerID, err := uuid.Parse(runner.String)
	return runnerID, branch, err
}

// ClaimReporterNotice marks the reporter of a Done task as told and returns
// them. Only the first call for a task claims.
func (r *tasks) ClaimReporterNotice(
	ctx context.Context,
	id uuid.UUID,
) (string, bool, error) {
	var reporter string
	err := r.db.QueryRowContext(ctx, `
		UPDATE tasks SET reporter_notified_at = ?
		WHERE id = ? AND status = 'done' AND reporter_id IS NOT NULL
			AND reporter_notified_at IS NULL
		RETURNING reporter_id`, micros(now()), id).Scan(&reporter)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return reporter, err == nil, err
}

// Move puts a task in a column; the Ready guard lives in the TaskService.
func (r *tasks) Move(
	ctx context.Context,
	id uuid.UUID,
	status models.Status,
) (*models.Task, error) {
	var moved *models.Task
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE tasks SET status = ?1, updated_at = ?2,
				ready_title = CASE WHEN ?1 = 'ready' THEN title END,
				ready_body = CASE WHEN ?1 = 'ready' THEN body END,
				pickup_blocked = CASE WHEN ?1 IN ('ready', 'backlog')
					THEN '' ELSE pickup_blocked END
			WHERE id = ?3`, string(status), micros(now()), id)
		if err != nil {
			return storageErr(err)
		}
		if err = needRow(res); err != nil {
			return err
		}
		moved, err = get(ctx, tx, id)
		return err
	})
	return moved, err
}

// ClearWait ends a task's wait; none is a no-op.
func (r *tasks) ClearWait(ctx context.Context, id uuid.UUID) error {
	return r.exec(ctx, `DELETE FROM task_wait WHERE task_id = ?`, id)
}

// SetWait records why a task waits, replacing an earlier wait.
func (r *tasks) SetWait(
	ctx context.Context,
	id uuid.UUID,
	w models.WaitParams,
	actor models.Actor,
) error {
	numbers := w.TaskNumbers
	if numbers == nil {
		numbers = []int64{}
	}
	encoded, err := json.Marshal(numbers)
	if err != nil {
		return err
	}
	return r.exec(ctx, `
		INSERT INTO task_wait
			(task_id, kind, task_numbers, text, review_at, set_by, set_at, pr_url,
				branch, head_sha, resume_count, parked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (task_id) DO UPDATE SET kind = excluded.kind,
			task_numbers = excluded.task_numbers, text = excluded.text,
			review_at = excluded.review_at, set_by = excluded.set_by,
			set_at = excluded.set_at, pr_url = excluded.pr_url,
			branch = excluded.branch, head_sha = excluded.head_sha,
			resume_count = excluded.resume_count, parked_at = excluded.parked_at`,
		id, string(w.Kind), string(encoded), w.Text, nullMicros(w.ReviewAt),
		actor.String(), micros(now()), w.PRURL, w.Branch, w.HeadSHA, w.ResumeCount,
		nullMicros(w.ParkedAt))
}

// AllMerged reports whether every numbered task exists and is Done, in Testing
// or merged.
func (r *tasks) AllMerged(ctx context.Context, numbers []int64) (bool, error) {
	if len(numbers) == 0 {
		return false, nil
	}
	args := make([]any, len(numbers))
	for i, n := range numbers {
		args[i] = n
	}
	var found, merged int
	err := r.db.QueryRowContext(ctx, `
		SELECT count(*), COALESCE(sum(status IN ('done', 'testing')
			OR merge_sha <> ''), 0)
		FROM tasks WHERE number IN (?`+strings.Repeat(",?", len(numbers)-1)+`)`,
		args...).Scan(&found, &merged)
	if err != nil {
		return false, storageErr(err)
	}
	return found == len(numbers) && merged == found, nil
}

// SetLabels replaces a task's labels without touching anything else.
func (r *tasks) SetLabels(ctx context.Context, id uuid.UUID, labels []string) error {
	encoded, err := encodeLabels(labels)
	if err != nil {
		return err
	}
	return r.exec(ctx, `UPDATE tasks SET labels = ?, updated_at = ? WHERE id = ?`,
		encoded, micros(now()), id)
}

// SetMergeSHA records the commit a task's pull request merged as.
func (r *tasks) SetMergeSHA(ctx context.Context, id uuid.UUID, sha string) error {
	return r.exec(ctx, `UPDATE tasks SET merge_sha = ? WHERE id = ?`, sha, id)
}

// BlockPickup records why a Ready task can't be auto-picked up, so NextReady
// passes it by. It never changes the status.
func (r *tasks) BlockPickup(
	ctx context.Context,
	id uuid.UUID,
	reason string,
) (*models.Task, error) {
	var blocked *models.Task
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		var err error
		blocked, err = blockPickup(ctx, tx, id, reason)
		return err
	})
	return blocked, err
}

func blockPickup(
	ctx context.Context,
	q queryer,
	id uuid.UUID,
	reason string,
) (*models.Task, error) {
	res, err := q.ExecContext(ctx,
		`UPDATE tasks SET pickup_blocked = ?, updated_at = ? WHERE id = ?`,
		reason, micros(now()), id)
	if err != nil {
		return nil, storageErr(err)
	}
	if err = needRow(res); err != nil {
		return nil, err
	}
	return get(ctx, q, id)
}

// AddComment appends a comment and bumps the task's updated_at.
func (r *tasks) AddComment(
	ctx context.Context,
	taskID uuid.UUID,
	author string,
	body string,
) (*models.Comment, error) {
	var c *models.Comment
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		var err error
		c, err = addComment(ctx, tx, taskID, author, body)
		return err
	})
	return c, err
}

func addComment(
	ctx context.Context,
	q queryer,
	taskID uuid.UUID,
	author, body string,
) (*models.Comment, error) {
	at := now()
	res, err := q.ExecContext(ctx,
		`UPDATE tasks SET updated_at = ? WHERE id = ?`, micros(at), taskID)
	if err != nil {
		return nil, storageErr(err)
	}
	if err = needRow(res); err != nil {
		return nil, err
	}
	c := models.Comment{
		ID: uuid.New(), TaskID: taskID, Author: author, Body: body, CreatedAt: at,
	}
	_, err = q.ExecContext(ctx, `
		INSERT INTO task_comments (id, task_id, author, body, created_at)
		VALUES (?, ?, ?, ?, ?)`, c.ID, taskID, author, body, micros(at))
	if err != nil {
		return nil, storageErr(err)
	}
	if err = observeSignals(ctx, q, taskID, body); err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *tasks) Comments(
	ctx context.Context,
	taskID uuid.UUID,
) ([]models.Comment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, task_id, author, body, created_at
		FROM task_comments WHERE task_id = ?
		ORDER BY created_at, rowid`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Comment{}
	for rows.Next() {
		var c models.Comment
		var at int64
		if err = rows.Scan(&c.ID, &c.TaskID, &c.Author, &c.Body, &at); err != nil {
			return nil, err
		}
		c.CreatedAt = fromMicros(at)
		out = append(out, c)
	}
	return out, rows.Err()
}

// MergedBetween lists tasks with a merge commit that last changed in [from, to].
func (r *tasks) MergedBetween(
	ctx context.Context,
	from, to time.Time,
) ([]models.Task, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, repo_id, status, merge_sha, updated_at FROM tasks
		WHERE merge_sha <> '' AND status IN ('testing', 'done')
		AND updated_at BETWEEN ? AND ?`, micros(from), micros(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Task{}
	for rows.Next() {
		var t models.Task
		var at int64
		if err = rows.Scan(&t.ID, &t.RepoID, &t.Status, &t.MergeSHA, &at); err != nil {
			return nil, err
		}
		t.UpdatedAt = fromMicros(at)
		out = append(out, t)
	}
	return out, rows.Err()
}

// NoteAutoPickupOff comments once on each approved Ready task whose repo has auto
// pickup off, so it never waits silently. The skip prefix lets NextReady clear
// the block, and pick the task up, once auto pickup is on.
func (r *tasks) NoteAutoPickupOff(ctx context.Context) error {
	return inTx(ctx, r.db, func(tx *sql.Tx) error {
		found, err := autoPickupOff(ctx, tx)
		if err != nil {
			return err
		}
		for id, repo := range found {
			reason := "auto pickup is off for " + repo
			if _, err = addComment(ctx, tx, id, pickupAuthor, "Not picked up: "+
				reason+". Turn it on in the repo settings, or press Run."); err != nil {
				return err
			}
			if _, err = blockPickup(ctx, tx, id, skipPrefix+reason); err != nil {
				return err
			}
		}
		return nil
	})
}

// autoPickupOff maps each approved, unblocked Ready task whose repo has auto
// pickup off to that repo's owner/name.
func autoPickupOff(ctx context.Context, q queryer) (map[uuid.UUID]string, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, r.owner || '/' || r.name
		FROM tasks t JOIN repos r ON r.id = t.repo_id
		WHERE t.status = 'ready' AND NOT r.auto_pickup
			AND t.ready_body IS NOT NULL AND t.pickup_blocked = ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var repo string
		if err = rows.Scan(&id, &repo); err != nil {
			return nil, err
		}
		found[id] = repo
	}
	return found, rows.Err()
}

// NextReady is the oldest highest-priority approved Ready task of a repo with
// auto pickup on, while the board is not paused, no job is queued, the running
// jobs leave a slot on the online runners, and the repo has no lingering pull
// request without a failed fix at its head; none is not found. The vetting of a
// task's dependencies is not here yet.
func (r *tasks) NextReady(ctx context.Context) (*models.PickupCandidate, error) {
	onlineSince := micros(now().Add(-models.OnlineWindow))
	var c models.PickupCandidate
	var blocked string
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `
			SELECT t.id, t.number, t.repo_id, t.ready_title, t.ready_body,
				t.pickup_blocked
			FROM tasks t JOIN repos r ON r.id = t.repo_id
			WHERE t.status = 'ready' AND r.auto_pickup AND r.archived_at IS NULL
				AND t.ready_body IS NOT NULL
				AND NOT EXISTS (SELECT 1 FROM task_wait w WHERE w.task_id = t.id)
				AND (t.pickup_blocked = '' OR t.pickup_blocked LIKE ? || '%')
				AND NOT (SELECT pickup_paused FROM board_settings)
				AND NOT EXISTS (SELECT 1 FROM jobs j WHERE j.status = 'queued')
				AND NOT EXISTS (
					SELECT 1 FROM lingering_pull_requests l
					WHERE l.repo_id = t.repo_id AND l.lingering
						AND l.failed_head_sha <> l.head_sha
				)
				AND (SELECT count(*) FROM jobs j WHERE j.status = 'running') < (
					SELECT COALESCE(sum(max_jobs), 0) FROM runners
					WHERE paired_at IS NOT NULL AND revoked_at IS NULL
						AND last_seen > ?
				)
			ORDER BY t.priority, t.created_at, t.id LIMIT 1`, skipPrefix, onlineSince,
		).Scan(&c.TaskID, &c.Number, &c.RepoID, &c.Title, &c.Body, &blocked)
		if err != nil {
			return storageErr(err)
		}
		if blocked != "" {
			_, err = blockPickup(ctx, tx, c.TaskID, "")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &c, nil
}
