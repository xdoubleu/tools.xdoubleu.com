package repositories

import (
	"context"

	"tools.xdoubleu.com/apps/taste/internal/models"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

type BacklogVerdictsRepository struct {
	db postgres.DB
}

func NewBacklogVerdictsRepository(db postgres.DB) *BacklogVerdictsRepository {
	return &BacklogVerdictsRepository{db: db}
}

// List returns every verdict stored for subject.
func (r *BacklogVerdictsRepository) List(
	ctx context.Context,
	subject string,
) ([]models.BacklogVerdict, error) {
	rows, err := r.db.Query(ctx, `
		SELECT subject, scope, domain, app, item_id, verdict, reason,
		       confidence, profile_hash, dismissed, scored_at
		FROM taste.backlog_verdicts WHERE subject = $1
		ORDER BY app, item_id`, subject)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()
	var out []models.BacklogVerdict
	for rows.Next() {
		var v models.BacklogVerdict
		if err = rows.Scan(
			&v.Subject, &v.Scope, &v.Domain, &v.App, &v.ItemID, &v.Verdict,
			&v.Reason, &v.Confidence, &v.ProfileHash, &v.Dismissed, &v.ScoredAt,
		); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out = append(out, v)
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}

// Save upserts verdicts, keeping an item's dismissed flag and never storing
// consider_dropping over it.
func (r *BacklogVerdictsRepository) Save(
	ctx context.Context,
	verdicts []models.BacklogVerdict,
) error {
	for _, v := range verdicts {
		_, err := r.db.Exec(ctx, `
			INSERT INTO taste.backlog_verdicts
			    (subject, scope, domain, app, item_id, verdict, reason,
			     confidence, profile_hash, dismissed, scored_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (subject, app, item_id) DO UPDATE
			SET scope = EXCLUDED.scope, domain = EXCLUDED.domain,
			    verdict = CASE
			        WHEN taste.backlog_verdicts.dismissed
			         AND EXCLUDED.verdict = 'consider_dropping' THEN 'keep'
			        ELSE EXCLUDED.verdict END,
			    reason = EXCLUDED.reason,
			    confidence = EXCLUDED.confidence,
			    profile_hash = EXCLUDED.profile_hash,
			    scored_at = EXCLUDED.scored_at`,
			v.Subject, v.Scope, v.Domain, v.App, v.ItemID, v.Verdict, v.Reason,
			v.Confidence, v.ProfileHash, v.Dismissed, v.ScoredAt)
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}
	return nil
}

// Dismiss marks an item kept for good: it becomes keep and is dismissed. It
// reports whether the item had a verdict.
func (r *BacklogVerdictsRepository) Dismiss(
	ctx context.Context,
	subject, app, itemID string,
) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE taste.backlog_verdicts
		SET dismissed = true, verdict = 'keep'
		WHERE subject = $1 AND app = $2 AND item_id = $3`, subject, app, itemID)
	if err != nil {
		return false, postgres.PgxErrorToHTTPError(err)
	}
	return tag.RowsAffected() == 1, nil
}
