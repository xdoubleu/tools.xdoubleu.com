package sqlite

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

type linkedPullRequests struct {
	db *sql.DB
}

const linkedColumns = `url, task_id, state, ci, review, checked_at, mergeable`

func collectLinked(rows *sql.Rows) ([]models.LinkedPullRequest, error) {
	defer rows.Close()
	out := []models.LinkedPullRequest{}
	for rows.Next() {
		var p models.LinkedPullRequest
		var at int64
		if err := rows.Scan(&p.URL, &p.TaskID, &p.State, &p.CI, &p.Review, &at,
			&p.Mergeable); err != nil {
			return nil, err
		}
		p.CheckedAt = fromMicros(at)
		out = append(out, p)
	}
	return out, rows.Err()
}

func upsertLinked(ctx context.Context, q queryer, p models.LinkedPullRequest) error {
	at := micros(now())
	var since any
	if p.Mergeable != "" {
		since = at
	}
	_, err := q.ExecContext(ctx, `
		INSERT INTO linked_pull_requests
			(url, task_id, state, ci, review, mergeable, unmergeable_since, checked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (url, task_id) DO UPDATE
		SET state = excluded.state, ci = excluded.ci, review = excluded.review,
			mergeable = excluded.mergeable,
			unmergeable_since = CASE WHEN excluded.mergeable = '' THEN NULL
				ELSE COALESCE(linked_pull_requests.unmergeable_since,
					excluded.unmergeable_since) END,
			checked_at = excluded.checked_at`,
		p.URL, p.TaskID, p.State, p.CI, p.Review, p.Mergeable, since, at)
	return storageErr(err)
}

// Upsert records what the poller read of a pull request that links a task.
func (r *linkedPullRequests) Upsert(
	ctx context.Context,
	p models.LinkedPullRequest,
) error {
	return upsertLinked(ctx, r.db, p)
}

// UpsertMany records several pull request reads at once.
func (r *linkedPullRequests) UpsertMany(
	ctx context.Context,
	ps []models.LinkedPullRequest,
) error {
	return inTx(ctx, r.db, func(tx *sql.Tx) error {
		for _, p := range ps {
			if err := upsertLinked(ctx, tx, p); err != nil {
				return err
			}
		}
		return nil
	})
}

// ByTask lists a task's linked pull requests, newest read first.
func (r *linkedPullRequests) ByTask(
	ctx context.Context,
	taskID uuid.UUID,
) ([]models.LinkedPullRequest, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+linkedColumns+` FROM linked_pull_requests
		WHERE task_id = ? ORDER BY checked_at DESC, url`, taskID)
	if err != nil {
		return nil, err
	}
	return collectLinked(rows)
}

// Open lists the pull requests not yet merged or closed, the ones read longest ago
// first.
func (r *linkedPullRequests) Open(
	ctx context.Context,
	limit int,
) ([]models.LinkedPullRequest, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+linkedColumns+` FROM linked_pull_requests
		WHERE state NOT IN ('merged', 'closed')
		ORDER BY checked_at LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	return collectLinked(rows)
}

// TasksForURLs maps each pull request url to the tasks linked to it.
func (r *linkedPullRequests) TasksForURLs(
	ctx context.Context,
	urls []string,
) (map[string][]uuid.UUID, error) {
	out := map[string][]uuid.UUID{}
	if len(urls) == 0 {
		return out, nil
	}
	args := make([]any, len(urls))
	for i, u := range urls {
		args[i] = u
	}
	query := "SELECT url, task_id FROM linked_pull_requests " + //nolint:gosec // ?s
		"WHERE url IN (" + placeholders(len(urls)) + ")"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var url string
		var id uuid.UUID
		if err = rows.Scan(&url, &id); err != nil {
			return nil, err
		}
		out[url] = append(out[url], id)
	}
	return out, rows.Err()
}

type lingeringPullRequests struct {
	db *sql.DB
}

// Replace records the armed pull requests of a repo as read, and forgets the
// repo's rows for any other. The head a fix job failed at is kept for a row that
// stays.
func (r *lingeringPullRequests) Replace(
	ctx context.Context,
	repoID uuid.UUID,
	ps []models.LingeringPullRequest,
) error {
	return inTx(ctx, r.db, func(tx *sql.Tx) error {
		args := []any{repoID}
		for _, p := range ps {
			args = append(args, p.URL)
		}
		query := "DELETE FROM lingering_pull_requests " + //nolint:gosec // ?s
			"WHERE repo_id = ? AND url NOT IN (" + placeholders(len(ps)) + ")"
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		at := micros(now())
		for _, p := range ps {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO lingering_pull_requests
					(url, repo_id, number, branch, head_sha, lingering, reason,
					 checked_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (url) DO UPDATE
				SET number = excluded.number, branch = excluded.branch,
					head_sha = excluded.head_sha, lingering = excluded.lingering,
					reason = excluded.reason, checked_at = excluded.checked_at`,
				p.URL, repoID, p.Number, p.Branch, p.HeadSHA, p.Lingering, p.Reason,
				at); err != nil {
				return storageErr(err)
			}
		}
		return nil
	})
}

// Tried is the head each pull request of a repo had when a fix job was last
// queued for it, by url; a pull request with none is absent.
func (r *lingeringPullRequests) Tried(
	ctx context.Context,
	repoID uuid.UUID,
) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT url, tried_head_sha FROM lingering_pull_requests
		WHERE repo_id = ? AND tried_head_sha <> ''`, repoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var url, head string
		if err = rows.Scan(&url, &head); err != nil {
			return nil, err
		}
		out[url] = head
	}
	return out, rows.Err()
}

// MarkTried records the head a fix job was queued at.
func (r *lingeringPullRequests) MarkTried(ctx context.Context, url, head string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE lingering_pull_requests SET tried_head_sha = ? WHERE url = ?`, head, url)
	return err
}

// MarkFailed records the head a fix job was given up at.
func (r *lingeringPullRequests) MarkFailed(
	ctx context.Context,
	url, head string,
) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE lingering_pull_requests SET failed_head_sha = ? WHERE url = ?`, head, url)
	return err
}

// Gating counts the lingering pull requests with no failed fix at their head.
func (r *lingeringPullRequests) Gating(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `
		SELECT count(*) FROM lingering_pull_requests
		WHERE lingering AND failed_head_sha <> head_sha`).Scan(&n)
	return n, err
}
