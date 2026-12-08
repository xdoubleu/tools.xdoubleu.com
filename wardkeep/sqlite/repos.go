package sqlite

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

type repos struct {
	db *sql.DB
}

const repoColumns = `id, owner, name, default_branch, time_limit_minutes,
	auto_pickup, require_review, sentry_project, red_pr_label,
	red_pr_branch_prefix, created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRepo(row rowScanner) (*models.Repo, error) {
	var r models.Repo
	var created, updated int64
	err := row.Scan(
		&r.ID, &r.Owner, &r.Name, &r.DefaultBranch, &r.TimeLimitMinutes,
		&r.AutoPickup, &r.RequireReview, &r.SentryProject, &r.RedPRLabel,
		&r.RedPRBranchPrefix, &created, &updated,
	)
	if err != nil {
		return nil, storageErr(err)
	}
	r.CreatedAt, r.UpdatedAt = fromMicros(created), fromMicros(updated)
	return &r, nil
}

// List returns every repo, ordered by owner and name.
func (r *repos) List(ctx context.Context) ([]models.Repo, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+repoColumns+` FROM repos ORDER BY owner, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Repo{}
	for rows.Next() {
		repo, scanErr := scanRepo(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *repo)
	}
	return out, rows.Err()
}

// Create inserts a repo; a repeated owner/name is a conflict.
func (r *repos) Create(
	ctx context.Context,
	repo models.Repo,
) (*models.Repo, error) {
	at := micros(now())
	return scanRepo(r.db.QueryRowContext(ctx, `
		INSERT INTO repos
			(id, owner, name, default_branch, time_limit_minutes, auto_pickup,
			 require_review, sentry_project, red_pr_label, red_pr_branch_prefix,
			 created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING `+repoColumns,
		uuid.New(), repo.Owner, repo.Name, repo.DefaultBranch,
		repo.TimeLimitMinutes, repo.AutoPickup, repo.RequireReview,
		repo.SentryProject, repo.RedPRLabel, repo.RedPRBranchPrefix, at, at,
	))
}

// Update replaces every field except the id.
func (r *repos) Update(
	ctx context.Context,
	repo models.Repo,
) (*models.Repo, error) {
	return scanRepo(r.db.QueryRowContext(ctx, `
		UPDATE repos SET
			owner = ?, name = ?, default_branch = ?, time_limit_minutes = ?,
			auto_pickup = ?, require_review = ?, sentry_project = ?,
			red_pr_label = ?, red_pr_branch_prefix = ?, updated_at = ?
		WHERE id = ?
		RETURNING `+repoColumns,
		repo.Owner, repo.Name, repo.DefaultBranch, repo.TimeLimitMinutes,
		repo.AutoPickup, repo.RequireReview, repo.SentryProject, repo.RedPRLabel,
		repo.RedPRBranchPrefix, micros(now()), repo.ID,
	))
}

// Get returns one repo.
func (r *repos) Get(ctx context.Context, id uuid.UUID) (*models.Repo, error) {
	return scanRepo(r.db.QueryRowContext(ctx,
		`SELECT `+repoColumns+` FROM repos WHERE id = ?`, id))
}
