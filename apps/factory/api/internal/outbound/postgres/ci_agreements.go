package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type CIAgreementsRepository struct {
	db postgres.DB
}

// Record stores one side's verdict for a commit (local picks local-ci, else
// ci-pass). It returns both verdicts the first time the commit has both.
func (r *CIAgreementsRepository) Record(
	ctx context.Context,
	owner, repo, sha string,
	local, passed bool,
) (domain.CIVerdicts, bool, error) {
	q := sqlc.New(r.db)
	var err error
	if local {
		err = q.InsertLocalVerdict(ctx, sqlc.InsertLocalVerdictParams{
			RepoOwner:   owner,
			RepoName:    repo,
			Sha:         sha,
			LocalPassed: pgtype.Bool{Bool: passed, Valid: true},
		})
	} else {
		err = q.InsertCIVerdict(ctx, sqlc.InsertCIVerdictParams{
			RepoOwner: owner,
			RepoName:  repo,
			Sha:       sha,
			CiPassed:  pgtype.Bool{Bool: passed, Valid: true},
		})
	}
	if err != nil {
		return domain.CIVerdicts{}, false, postgres.PgxErrorToHTTPError(err)
	}
	row, err := q.CompareVerdicts(ctx, sqlc.CompareVerdictsParams{
		RepoOwner: owner,
		RepoName:  repo,
		Sha:       sha,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CIVerdicts{Local: false, CI: false}, false, nil
	}
	if err != nil {
		return domain.CIVerdicts{}, false, postgres.PgxErrorToHTTPError(err)
	}
	return domain.CIVerdicts{Local: row.LocalPassed.Bool, CI: row.CiPassed.Bool}, true, nil
}
