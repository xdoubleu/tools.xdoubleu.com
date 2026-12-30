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

type RunnersRepository struct {
	db postgres.DB
}

func runnerFromRow(
	id uuid.UUID, name, createdBy string, createdAt time.Time,
	pairingExpiresAt, pairedAt, lastSeen *time.Time, version string,
	revokedAt *time.Time, jobsOff string,
) *domain.Runner {
	return &domain.Runner{
		ID:               id,
		Name:             name,
		CreatedBy:        createdBy,
		CreatedAt:        createdAt,
		PairingExpiresAt: pairingExpiresAt,
		PairedAt:         pairedAt,
		LastSeen:         lastSeen,
		Version:          version,
		RevokedAt:        revokedAt,
		JobsOff:          jobsOff,
	}
}

func runnerFromCreate(row sqlc.CreateRunnerRow, err error) (*domain.Runner, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return runnerFromRow(row.ID, row.Name, row.CreatedBy, row.CreatedAt.Time,
		timePtr(row.PairingExpiresAt), timePtr(row.PairedAt),
		timePtr(row.LastSeen), row.Version, timePtr(row.RevokedAt),
		row.JobsOff), nil
}

func runnerFromPair(row sqlc.PairRunnerRow, err error) (*domain.Runner, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return runnerFromRow(row.ID, row.Name, row.CreatedBy, row.CreatedAt.Time,
		timePtr(row.PairingExpiresAt), timePtr(row.PairedAt),
		timePtr(row.LastSeen), row.Version, timePtr(row.RevokedAt),
		row.JobsOff), nil
}

func runnerFromByToken(row sqlc.RunnerByTokenRow, err error) (*domain.Runner, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return runnerFromRow(row.ID, row.Name, row.CreatedBy, row.CreatedAt.Time,
		timePtr(row.PairingExpiresAt), timePtr(row.PairedAt),
		timePtr(row.LastSeen), row.Version, timePtr(row.RevokedAt),
		row.JobsOff), nil
}

func runnerFromRevoke(row sqlc.RevokeRunnerRow, err error) (*domain.Runner, error) {
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return runnerFromRow(row.ID, row.Name, row.CreatedBy, row.CreatedAt.Time,
		timePtr(row.PairingExpiresAt), timePtr(row.PairedAt),
		timePtr(row.LastSeen), row.Version, timePtr(row.RevokedAt),
		row.JobsOff), nil
}

func runnerFromList(row sqlc.ListRunnersRow) *domain.Runner {
	return runnerFromRow(row.ID, row.Name, row.CreatedBy, row.CreatedAt.Time,
		timePtr(row.PairingExpiresAt), timePtr(row.PairedAt),
		timePtr(row.LastSeen), row.Version, timePtr(row.RevokedAt),
		row.JobsOff)
}

func nullableText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

// Create adds a runner waiting to pair with the code whose hash it is given.
// A runner that never paired and whose code ran out stops holding the one
// active slot; another active runner makes this a conflict.
func (r *RunnersRepository) Create(
	ctx context.Context,
	name, createdBy, pairingHash string,
	expiresAt time.Time,
) (*domain.Runner, error) {
	q := sqlc.New(r.db)
	if err := q.ExpireStaleRunners(ctx); err != nil {
		return nil, err
	}
	row, err := q.CreateRunner(ctx, sqlc.CreateRunnerParams{
		Name:        name,
		CreatedBy:   createdBy,
		PairingHash: nullableText(pairingHash),
		PairingExpiresAt: pgtype.Timestamptz{
			Time: expiresAt, Valid: true, InfinityModifier: pgtype.Finite,
		},
	})
	return runnerFromCreate(row, err)
}

// Pair trades a valid, unused pairing code for the device token hash in one
// statement, so a code works once. An unknown, used, expired or revoked code is
// not found.
func (r *RunnersRepository) Pair(
	ctx context.Context,
	pairingHash, tokenHash, version string,
) (*domain.Runner, error) {
	row, err := sqlc.New(r.db).PairRunner(ctx, sqlc.PairRunnerParams{
		PairingHash: nullableText(pairingHash),
		TokenHash:   nullableText(tokenHash),
		Version:     version,
	})
	return runnerFromPair(row, err)
}

// ByToken returns the active runner a device token hash belongs to.
func (r *RunnersRepository) ByToken(
	ctx context.Context,
	tokenHash string,
) (*domain.Runner, error) {
	row, err := sqlc.New(r.db).RunnerByToken(ctx, nullableText(tokenHash))
	return runnerFromByToken(row, err)
}

// Touch records that the runner was heard from; a runner revoked meanwhile is
// not found. An empty version keeps the last one.
func (r *RunnersRepository) Touch(
	ctx context.Context,
	id uuid.UUID,
	version string,
) error {
	done, err := sqlc.New(r.db).TouchRunner(ctx, sqlc.TouchRunnerParams{
		ID:      id,
		Column2: version,
	})
	if err != nil {
		return err
	}
	if done == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}

// SetJobsOff records why the runner's job loop is off; "" clears it.
func (r *RunnersRepository) SetJobsOff(
	ctx context.Context,
	id uuid.UUID,
	reason string,
) error {
	return sqlc.New(r.db).SetRunnerJobsOff(ctx, sqlc.SetRunnerJobsOffParams{
		ID:      id,
		JobsOff: reason,
	})
}

// SetMaxJobs records how many jobs the runner runs at once.
func (r *RunnersRepository) SetMaxJobs(
	ctx context.Context,
	id uuid.UUID,
	maxJobs int,
) error {
	return sqlc.New(r.db).SetRunnerMaxJobs(ctx, sqlc.SetRunnerMaxJobsParams{
		ID:      id,
		MaxJobs: int32(maxJobs), //nolint:gosec // small job count
	})
}

// List returns every runner, newest first, revoked ones included.
func (r *RunnersRepository) List(ctx context.Context) ([]domain.Runner, error) {
	rows, err := sqlc.New(r.db).ListRunners(ctx)
	if err != nil {
		return nil, err
	}
	out := []domain.Runner{}
	for _, row := range rows {
		out = append(out, *runnerFromList(row))
	}
	return out, nil
}

// Revoke ends a runner; its token stops authenticating at once. Revoking a
// revoked runner keeps its first revoke time.
func (r *RunnersRepository) Revoke(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Runner, error) {
	row, err := sqlc.New(r.db).RevokeRunner(ctx, id)
	return runnerFromRevoke(row, err)
}
