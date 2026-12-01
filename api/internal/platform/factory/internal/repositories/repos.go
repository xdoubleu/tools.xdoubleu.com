package repositories

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

type ReposRepository struct {
	db postgres.DB
}

const repoColumns = `id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_project, red_pr_label, red_pr_branch_prefix, created_at, updated_at`

func scanRepo(row rowScanner) (*models.Repo, error) {
	var r models.Repo
	err := row.Scan(
		&r.ID, &r.Owner, &r.Name, &r.DefaultBranch,
		&r.TimeLimitMinutes, &r.AutoPickup, &r.RequireReview,
		&r.SentryProject, &r.RedPRLabel, &r.RedPRBranchPrefix, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &r, nil
}

// List returns every repo, ordered by owner and name.
func (r *ReposRepository) List(ctx context.Context) ([]models.Repo, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+repoColumns+` FROM factory.repos ORDER BY owner, name`)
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
func (r *ReposRepository) Create(
	ctx context.Context,
	repo models.Repo,
) (*models.Repo, error) {
	return scanRepo(r.db.QueryRow(ctx, `
		INSERT INTO factory.repos
			(owner, name, default_branch,
			 time_limit_minutes, auto_pickup, require_review,
			 sentry_project, red_pr_label, red_pr_branch_prefix)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+repoColumns,
		repo.Owner, repo.Name, repo.DefaultBranch,
		repo.TimeLimitMinutes, repo.AutoPickup, repo.RequireReview,
		repo.SentryProject, repo.RedPRLabel, repo.RedPRBranchPrefix,
	))
}

// Update replaces every field except the id.
func (r *ReposRepository) Update(
	ctx context.Context,
	repo models.Repo,
) (*models.Repo, error) {
	return scanRepo(r.db.QueryRow(ctx, `
		UPDATE factory.repos SET
			owner = $2, name = $3, default_branch = $4,
			time_limit_minutes = $5, auto_pickup = $6, require_review = $10,
			sentry_project = $7, red_pr_label = $8, red_pr_branch_prefix = $9,
			updated_at = now()
		WHERE id = $1
		RETURNING `+repoColumns,
		repo.ID, repo.Owner, repo.Name, repo.DefaultBranch,
		repo.TimeLimitMinutes, repo.AutoPickup,
		repo.SentryProject, repo.RedPRLabel, repo.RedPRBranchPrefix, repo.RequireReview,
	))
}

// Get returns one repo.
func (r *ReposRepository) Get(
	ctx context.Context,
	id uuid.UUID,
) (*models.Repo, error) {
	return scanRepo(r.db.QueryRow(ctx, `
		SELECT `+repoColumns+` FROM factory.repos WHERE id = $1`, id))
}
