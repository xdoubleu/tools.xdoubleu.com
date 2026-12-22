package repositories

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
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
) (models.CIVerdicts, bool, error) {
	column := "ci_passed"
	if local {
		column = "local_passed"
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO factory.ci_agreements (repo_owner, repo_name, sha, `+column+`)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (repo_owner, repo_name, sha) DO UPDATE SET `+column+` = $4`,
		owner, repo, sha, passed)
	if err != nil {
		return models.CIVerdicts{}, false, postgres.PgxErrorToHTTPError(err)
	}
	var v models.CIVerdicts
	err = r.db.QueryRow(ctx, `
		UPDATE factory.ci_agreements SET compared_at = now()
		WHERE repo_owner = $1 AND repo_name = $2 AND sha = $3
		AND local_passed IS NOT NULL AND ci_passed IS NOT NULL
		AND compared_at IS NULL
		RETURNING local_passed, ci_passed`, owner, repo, sha).Scan(&v.Local, &v.CI)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.CIVerdicts{Local: false, CI: false}, false, nil
	}
	if err != nil {
		return models.CIVerdicts{}, false, postgres.PgxErrorToHTTPError(err)
	}
	return v, true, nil
}
