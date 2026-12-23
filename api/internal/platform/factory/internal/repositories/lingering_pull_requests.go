package repositories

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

type LingeringPullRequestsRepository struct {
	db postgres.DB
}

// ReplaceMany records the armed pull requests of each repo as read, and forgets
// a repo's rows for any other: those merged, closed or disarmed since. The head a
// fix job failed at is kept for a row that stays. It is one statement however
// many repos there are.
func (r *LingeringPullRequestsRepository) ReplaceMany(
	ctx context.Context,
	byRepo map[uuid.UUID][]domain.LingeringPullRequest,
) error {
	if len(byRepo) == 0 {
		return nil
	}
	repoIDs := make([]uuid.UUID, 0, len(byRepo))
	var urls, branches, heads, reasons []string
	var rowRepos []uuid.UUID
	var numbers []int
	var lingering []bool
	for repoID, ps := range byRepo {
		repoIDs = append(repoIDs, repoID)
		for _, p := range ps {
			rowRepos = append(rowRepos, repoID)
			urls = append(urls, p.URL)
			numbers = append(numbers, p.Number)
			branches = append(branches, p.Branch)
			heads = append(heads, p.HeadSHA)
			lingering = append(lingering, p.Lingering)
			reasons = append(reasons, p.Reason)
		}
	}
	_, err := r.db.Exec(ctx, `
		WITH gone AS (
			DELETE FROM factory.lingering_pull_requests l
			WHERE l.repo_id = ANY($1::uuid[]) AND NOT EXISTS (
				SELECT 1 FROM unnest($2::uuid[], $3::text[]) AS k(repo_id, url)
				WHERE k.repo_id = l.repo_id AND k.url = l.url)
		)
		INSERT INTO factory.lingering_pull_requests
			(url, repo_id, number, branch, head_sha, lingering, reason)
		SELECT u.url, u.repo_id, u.number, u.branch, u.head_sha, u.lingering, u.reason
		FROM unnest($2::uuid[], $3::text[], $4::int[], $5::text[], $6::text[],
			$7::bool[], $8::text[])
			AS u(repo_id, url, number, branch, head_sha, lingering, reason)
		ON CONFLICT (url) DO UPDATE
		SET number = EXCLUDED.number, branch = EXCLUDED.branch,
			head_sha = EXCLUDED.head_sha, lingering = EXCLUDED.lingering,
			reason = EXCLUDED.reason, checked_at = now()`,
		repoIDs, rowRepos, urls, numbers, branches, heads, lingering, reasons)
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

// Gating lists the lingering pull requests with no failed fix at their head, the
// ones NextReady waits on.
func (r *LingeringPullRequestsRepository) Gating(
	ctx context.Context,
) ([]domain.LingeringPullRequest, error) {
	rows, err := r.db.Query(ctx, `
		SELECT url, repo_id, number, branch, head_sha, reason
		FROM factory.lingering_pull_requests
		WHERE lingering AND failed_head_sha <> head_sha
		ORDER BY url`)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()
	var out []domain.LingeringPullRequest
	for rows.Next() {
		p := domain.LingeringPullRequest{
			URL: "", RepoID: uuid.Nil, Number: 0, Branch: "", HeadSHA: "",
			Lingering: true, Reason: "", Author: "",
		}
		if err = rows.Scan(&p.URL, &p.RepoID, &p.Number, &p.Branch, &p.HeadSHA,
			&p.Reason); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out = append(out, p)
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}
