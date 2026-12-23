package repositories

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

type ReposRepository struct {
	db postgres.DB
}

const repoColumns = `id, owner, name, default_branch,
	time_limit_minutes, auto_pickup, require_review,
	sentry_projects, red_pr_label, red_pr_branch_prefix, alert_secret_hash,
	archived_at, created_at, updated_at`

func scanRepo(row rowScanner) (*domain.Repo, error) {
	var r domain.Repo
	err := row.Scan(
		&r.ID, &r.Owner, &r.Name, &r.DefaultBranch,
		&r.TimeLimitMinutes, &r.AutoPickup, &r.RequireReview,
		&r.SentryProjects, &r.RedPRLabel, &r.RedPRBranchPrefix,
		&r.AlertSecretHash, &r.ArchivedAt,
		&r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &r, nil
}

// List returns every repo, ordered by owner and name.
func (r *ReposRepository) List(ctx context.Context) ([]domain.Repo, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+repoColumns+` FROM factory.repos
		WHERE archived_at IS NULL ORDER BY owner, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []domain.Repo{}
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
	repo domain.Repo,
) (*domain.Repo, error) {
	if repo.SentryProjects == nil {
		repo.SentryProjects = []string{}
	}
	return scanRepo(r.db.QueryRow(ctx, `
		INSERT INTO factory.repos
			(owner, name, default_branch,
			 time_limit_minutes, auto_pickup, require_review,
			 sentry_projects, red_pr_label, red_pr_branch_prefix)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+repoColumns,
		repo.Owner, repo.Name, repo.DefaultBranch,
		repo.TimeLimitMinutes, repo.AutoPickup, repo.RequireReview,
		repo.SentryProjects, repo.RedPRLabel, repo.RedPRBranchPrefix,
	))
}

// Update replaces every field except the id.
func (r *ReposRepository) Update(
	ctx context.Context,
	repo domain.Repo,
) (*domain.Repo, error) {
	if repo.SentryProjects == nil {
		repo.SentryProjects = []string{}
	}
	return scanRepo(r.db.QueryRow(ctx, `
		UPDATE factory.repos SET
			owner = $2, name = $3, default_branch = $4,
			time_limit_minutes = $5, auto_pickup = $6, require_review = $10,
			sentry_projects = $7, red_pr_label = $8, red_pr_branch_prefix = $9,
			updated_at = now()
		WHERE id = $1 AND archived_at IS NULL
		RETURNING `+repoColumns,
		repo.ID, repo.Owner, repo.Name, repo.DefaultBranch,
		repo.TimeLimitMinutes, repo.AutoPickup,
		repo.SentryProjects, repo.RedPRLabel, repo.RedPRBranchPrefix, repo.RequireReview,
	))
}

// Get returns one repo.
func (r *ReposRepository) Get(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Repo, error) {
	return scanRepo(r.db.QueryRow(ctx, `
		SELECT `+repoColumns+` FROM factory.repos WHERE id = $1`, id))
}

// SetAlertSecretHash stores the hash of a freshly generated alert secret.
func (r *ReposRepository) SetAlertSecretHash(
	ctx context.Context,
	id uuid.UUID,
	hash string,
) (*domain.Repo, error) {
	return scanRepo(r.db.QueryRow(ctx, `
		UPDATE factory.repos SET alert_secret_hash = $2, updated_at = now()
		WHERE id = $1 AND archived_at IS NULL
		RETURNING `+repoColumns, id, hash))
}

// Archive hides a repo, disables its routines and cancels its queued jobs.
// Archiving twice keeps the first time.
func (r *ReposRepository) Archive(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Repo, error) {
	//nolint:exhaustruct // default tx options
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	repo, err := scanRepo(tx.QueryRow(ctx, `
		UPDATE factory.repos SET
			archived_at = COALESCE(archived_at, now()), updated_at = now()
		WHERE id = $1
		RETURNING `+repoColumns, id))
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx,
		`UPDATE factory.routines SET enabled = false WHERE repo_id = $1`, id,
	); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if _, err = tx.Exec(ctx, `
		UPDATE factory.jobs SET status = 'cancelled', finished_at = now(),
			outcome = 'The repo was removed from the board.'
		WHERE repo_id = $1 AND status = 'queued'`, id,
	); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return repo, nil
}
