package repositories

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

type LingeringPullRequestsRepository struct {
	db postgres.DB
}

// Replace records the armed pull requests of a repo as read, and forgets the
// repo's rows for any other: those merged, closed or disarmed since. The head a
// fix job failed at is kept for a row that stays.
func (r *LingeringPullRequestsRepository) Replace(
	ctx context.Context,
	repoID uuid.UUID,
	ps []models.LingeringPullRequest,
) error {
	urls := make([]string, len(ps))
	numbers := make([]int, len(ps))
	branches := make([]string, len(ps))
	heads := make([]string, len(ps))
	lingering := make([]bool, len(ps))
	reasons := make([]string, len(ps))
	for i, p := range ps {
		urls[i], numbers[i], branches[i], heads[i] = p.URL, p.Number, p.Branch, p.HeadSHA
		lingering[i], reasons[i] = p.Lingering, p.Reason
	}
	_, err := r.db.Exec(ctx, `
		WITH gone AS (
			DELETE FROM factory.lingering_pull_requests
			WHERE repo_id = $1 AND url <> ALL($2::text[])
		)
		INSERT INTO factory.lingering_pull_requests
			(url, repo_id, number, branch, head_sha, lingering, reason)
		SELECT u.url, $1, u.number, u.branch, u.head_sha, u.lingering, u.reason
		FROM unnest($2::text[], $3::int[], $4::text[], $5::text[], $6::bool[],
			$7::text[]) AS u(url, number, branch, head_sha, lingering, reason)
		ON CONFLICT (url) DO UPDATE
		SET number = EXCLUDED.number, branch = EXCLUDED.branch,
			head_sha = EXCLUDED.head_sha, lingering = EXCLUDED.lingering,
			reason = EXCLUDED.reason, checked_at = now()`,
		repoID, urls, numbers, branches, heads, lingering, reasons)
	return postgres.PgxErrorToHTTPError(err)
}

// Tried is the head each pull request of a repo had when a fix job was last
// queued for it, by url; a pull request with none is absent.
func (r *LingeringPullRequestsRepository) Tried(
	ctx context.Context,
	repoID uuid.UUID,
) (map[string]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT url, tried_head_sha FROM factory.lingering_pull_requests
		WHERE repo_id = $1 AND tried_head_sha <> ''`, repoID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var url, head string
		if err = rows.Scan(&url, &head); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out[url] = head
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}

// MarkTried records the head a fix job was queued at.
func (r *LingeringPullRequestsRepository) MarkTried(
	ctx context.Context,
	url, head string,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE factory.lingering_pull_requests SET tried_head_sha = $2
		WHERE url = $1`, url, head)
	return postgres.PgxErrorToHTTPError(err)
}

// MarkFailed records the head a fix job was given up at.
func (r *LingeringPullRequestsRepository) MarkFailed(
	ctx context.Context,
	url, head string,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE factory.lingering_pull_requests SET failed_head_sha = $2
		WHERE url = $1`, url, head)
	return postgres.PgxErrorToHTTPError(err)
}

// Gating counts the lingering pull requests with no failed fix at their head, the
// ones NextReady waits on.
func (r *LingeringPullRequestsRepository) Gating(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT count(*) FROM factory.lingering_pull_requests
		WHERE lingering AND failed_head_sha <> head_sha`).Scan(&n)
	return n, postgres.PgxErrorToHTTPError(err)
}
