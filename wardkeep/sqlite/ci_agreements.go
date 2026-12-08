package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"tools.xdoubleu.com/wardkeep/models"
)

type ciAgreements struct {
	db *sql.DB
}

// Record stores one side's verdict for a commit (local picks local-ci, else
// ci-pass). It returns both verdicts the first time the commit has both.
func (r *ciAgreements) Record(
	ctx context.Context,
	owner, repo, sha string,
	local, passed bool,
) (models.CIVerdicts, bool, error) {
	column := "ci_passed"
	if local {
		column = "local_passed"
	}
	var v models.CIVerdicts
	found := false
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		at := micros(now())
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ci_agreements (repo_owner, repo_name, sha, `+column+`, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (repo_owner, repo_name, sha) DO UPDATE SET `+column+` = ?`,
			owner, repo, sha, passed, at, passed); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `
			UPDATE ci_agreements SET compared_at = ?
			WHERE repo_owner = ? AND repo_name = ? AND sha = ?
				AND local_passed IS NOT NULL AND ci_passed IS NOT NULL
				AND compared_at IS NULL
			RETURNING local_passed, ci_passed`, at, owner, repo, sha,
		).Scan(&v.Local, &v.CI)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	if err != nil {
		return models.CIVerdicts{Local: false, CI: false}, false, err
	}
	return v, found, nil
}
