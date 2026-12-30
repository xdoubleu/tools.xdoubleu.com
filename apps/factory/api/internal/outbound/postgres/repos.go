package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type ReposRepository struct {
	db postgres.DB
}

func timePtr(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	t := ts.Time
	return &t
}

func repoFromRow(
	id uuid.UUID, owner, name, defaultBranch string,
	timeLimit int32, autoPickup, requireReview bool,
	sentryProjects []string, redPRLabel, redPRBranchPrefix, alertSecretHash string,
	archivedAt, createdAt, updatedAt pgtype.Timestamptz,
) *domain.Repo {
	return &domain.Repo{
		ID:                id,
		Owner:             owner,
		Name:              name,
		DefaultBranch:     defaultBranch,
		TimeLimitMinutes:  int(timeLimit),
		AutoPickup:        autoPickup,
		RequireReview:     requireReview,
		SentryProjects:    sentryProjects,
		RedPRLabel:        redPRLabel,
		RedPRBranchPrefix: redPRBranchPrefix,
		AlertSecretHash:   alertSecretHash,
		ArchivedAt:        timePtr(archivedAt),
		CreatedAt:         createdAt.Time,
		UpdatedAt:         updatedAt.Time,
	}
}

func repoFromGet(row sqlc.GetRepoRow, err error) (*domain.Repo, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return repoFromRow(row.ID, row.Owner, row.Name, row.DefaultBranch,
		row.TimeLimitMinutes, row.AutoPickup, row.RequireReview,
		row.SentryProjects, row.RedPrLabel, row.RedPrBranchPrefix,
		row.AlertSecretHash, row.ArchivedAt, row.CreatedAt, row.UpdatedAt), nil
}

func repoFromList(row sqlc.ListReposRow) *domain.Repo {
	return repoFromRow(row.ID, row.Owner, row.Name, row.DefaultBranch,
		row.TimeLimitMinutes, row.AutoPickup, row.RequireReview,
		row.SentryProjects, row.RedPrLabel, row.RedPrBranchPrefix,
		row.AlertSecretHash, row.ArchivedAt, row.CreatedAt, row.UpdatedAt)
}

func repoFromCreate(row sqlc.CreateRepoRow, err error) (*domain.Repo, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return repoFromRow(row.ID, row.Owner, row.Name, row.DefaultBranch,
		row.TimeLimitMinutes, row.AutoPickup, row.RequireReview,
		row.SentryProjects, row.RedPrLabel, row.RedPrBranchPrefix,
		row.AlertSecretHash, row.ArchivedAt, row.CreatedAt, row.UpdatedAt), nil
}

func repoFromUpdate(row sqlc.UpdateRepoRow, err error) (*domain.Repo, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return repoFromRow(row.ID, row.Owner, row.Name, row.DefaultBranch,
		row.TimeLimitMinutes, row.AutoPickup, row.RequireReview,
		row.SentryProjects, row.RedPrLabel, row.RedPrBranchPrefix,
		row.AlertSecretHash, row.ArchivedAt, row.CreatedAt, row.UpdatedAt), nil
}

func repoFromAlertSecret(
	row sqlc.SetRepoAlertSecretHashRow, err error,
) (*domain.Repo, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return repoFromRow(row.ID, row.Owner, row.Name, row.DefaultBranch,
		row.TimeLimitMinutes, row.AutoPickup, row.RequireReview,
		row.SentryProjects, row.RedPrLabel, row.RedPrBranchPrefix,
		row.AlertSecretHash, row.ArchivedAt, row.CreatedAt, row.UpdatedAt), nil
}

func repoFromArchive(row sqlc.ArchiveRepoRow, err error) (*domain.Repo, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return repoFromRow(row.ID, row.Owner, row.Name, row.DefaultBranch,
		row.TimeLimitMinutes, row.AutoPickup, row.RequireReview,
		row.SentryProjects, row.RedPrLabel, row.RedPrBranchPrefix,
		row.AlertSecretHash, row.ArchivedAt, row.CreatedAt, row.UpdatedAt), nil
}

// List returns every repo, ordered by owner and name.
func (r *ReposRepository) List(ctx context.Context) ([]domain.Repo, error) {
	rows, err := sqlc.New(r.db).ListRepos(ctx)
	if err != nil {
		return nil, err
	}
	out := []domain.Repo{}
	for _, row := range rows {
		out = append(out, *repoFromList(row))
	}
	return out, nil
}

// Create inserts a repo; a repeated owner/name is a conflict.
func (r *ReposRepository) Create(
	ctx context.Context,
	repo domain.Repo,
) (*domain.Repo, error) {
	if repo.SentryProjects == nil {
		repo.SentryProjects = []string{}
	}
	row, err := sqlc.New(r.db).CreateRepo(ctx, sqlc.CreateRepoParams{
		Owner:             repo.Owner,
		Name:              repo.Name,
		DefaultBranch:     repo.DefaultBranch,
		TimeLimitMinutes:  int32(repo.TimeLimitMinutes), //nolint:gosec // bounded minutes
		AutoPickup:        repo.AutoPickup,
		RequireReview:     repo.RequireReview,
		SentryProjects:    repo.SentryProjects,
		RedPrLabel:        repo.RedPRLabel,
		RedPrBranchPrefix: repo.RedPRBranchPrefix,
	})
	return repoFromCreate(row, err)
}

// Update replaces every field except the id.
func (r *ReposRepository) Update(
	ctx context.Context,
	repo domain.Repo,
) (*domain.Repo, error) {
	if repo.SentryProjects == nil {
		repo.SentryProjects = []string{}
	}
	row, err := sqlc.New(r.db).UpdateRepo(ctx, sqlc.UpdateRepoParams{
		ID:                repo.ID,
		Owner:             repo.Owner,
		Name:              repo.Name,
		DefaultBranch:     repo.DefaultBranch,
		TimeLimitMinutes:  int32(repo.TimeLimitMinutes), //nolint:gosec // bounded minutes
		AutoPickup:        repo.AutoPickup,
		RequireReview:     repo.RequireReview,
		SentryProjects:    repo.SentryProjects,
		RedPrLabel:        repo.RedPRLabel,
		RedPrBranchPrefix: repo.RedPRBranchPrefix,
	})
	return repoFromUpdate(row, err)
}

// Get returns one repo.
func (r *ReposRepository) Get(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Repo, error) {
	row, err := sqlc.New(r.db).GetRepo(ctx, id)
	return repoFromGet(row, err)
}

// SetAlertSecretHash stores the hash of a freshly generated alert secret.
func (r *ReposRepository) SetAlertSecretHash(
	ctx context.Context,
	id uuid.UUID,
	hash string,
) (*domain.Repo, error) {
	row, err := sqlc.New(r.db).SetRepoAlertSecretHash(
		ctx, sqlc.SetRepoAlertSecretHashParams{
			ID:              id,
			AlertSecretHash: hash,
		},
	)
	return repoFromAlertSecret(row, err)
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

	q := sqlc.New(tx)
	row, err := q.ArchiveRepo(ctx, id)
	repo, err := repoFromArchive(row, err)
	if err != nil {
		return nil, err
	}
	if err = q.DisableRepoRoutines(ctx, id); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if err = q.CancelRepoQueuedJobs(ctx, &id); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return repo, nil
}
