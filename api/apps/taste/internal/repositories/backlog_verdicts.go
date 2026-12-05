package repositories

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/taste/internal/models"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

type BacklogVerdictsRepository struct {
	db postgres.DB
}

func NewBacklogVerdictsRepository(db postgres.DB) *BacklogVerdictsRepository {
	return &BacklogVerdictsRepository{db: db}
}

// List returns the verdicts of subject's items still on a backlog.
func (r *BacklogVerdictsRepository) List(
	ctx context.Context,
	subject string,
) ([]models.BacklogVerdict, error) {
	return r.query(ctx, "removed_at IS NULL", subject, 0)
}

// Feedback returns the newest verdicts of subject's kept items and of items
// removed from their backlog, up to limit.
func (r *BacklogVerdictsRepository) Feedback(
	ctx context.Context,
	subject string,
	limit int,
) ([]models.BacklogVerdict, error) {
	return r.query(ctx, "(dismissed OR removed_at IS NOT NULL) AND title <> ''",
		subject, limit)
}

// query reads subject's verdicts matching where, newest first when limited.
func (r *BacklogVerdictsRepository) query(
	ctx context.Context,
	where, subject string,
	limit int,
) ([]models.BacklogVerdict, error) {
	order := "app, item_id"
	if limit > 0 {
		order = "COALESCE(removed_at, scored_at) DESC, app, item_id"
	}
	rows, err := r.db.Query(ctx, `
		SELECT subject, scope, domain, app, item_id, title, verdict, reason,
		       confidence, profile_hash, dismissed, scored_at, removed_at
		FROM taste.backlog_verdicts WHERE subject = $1 AND `+where+`
		ORDER BY `+order+` LIMIT NULLIF($2, 0)`, subject, limit)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()
	var out []models.BacklogVerdict
	for rows.Next() {
		var v models.BacklogVerdict
		if err = rows.Scan(
			&v.Subject, &v.Scope, &v.Domain, &v.App, &v.ItemID, &v.Title, &v.Verdict,
			&v.Reason, &v.Confidence, &v.ProfileHash, &v.Dismissed, &v.ScoredAt,
			&v.RemovedAt,
		); err != nil {
			return nil, postgres.PgxErrorToHTTPError(err)
		}
		out = append(out, v)
	}
	return out, postgres.PgxErrorToHTTPError(rows.Err())
}

// MarkRemoved records that verdicts' items left their app's backlog at at.
func (r *BacklogVerdictsRepository) MarkRemoved(
	ctx context.Context,
	verdicts []models.BacklogVerdict,
	at time.Time,
) error {
	for _, v := range verdicts {
		_, err := r.db.Exec(ctx, `
			UPDATE taste.backlog_verdicts SET removed_at = $4
			WHERE subject = $1 AND app = $2 AND item_id = $3`,
			v.Subject, v.App, v.ItemID, at)
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}
	return nil
}

// Save upserts verdicts, keeping an item's dismissed flag and never storing
// consider_dropping over it. An item saved again is back on its backlog.
func (r *BacklogVerdictsRepository) Save(
	ctx context.Context,
	verdicts []models.BacklogVerdict,
) error {
	for _, v := range verdicts {
		_, err := r.db.Exec(ctx, `
			INSERT INTO taste.backlog_verdicts
			    (subject, scope, domain, app, item_id, title, verdict, reason,
			     confidence, profile_hash, dismissed, scored_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (subject, app, item_id) DO UPDATE
			SET scope = EXCLUDED.scope, domain = EXCLUDED.domain,
			    title = EXCLUDED.title, removed_at = NULL,
			    verdict = CASE
			        WHEN taste.backlog_verdicts.dismissed
			         AND EXCLUDED.verdict = 'consider_dropping' THEN 'keep'
			        ELSE EXCLUDED.verdict END,
			    reason = EXCLUDED.reason,
			    confidence = EXCLUDED.confidence,
			    profile_hash = EXCLUDED.profile_hash,
			    scored_at = EXCLUDED.scored_at`,
			v.Subject, v.Scope, v.Domain, v.App, v.ItemID, v.Title, v.Verdict,
			v.Reason, v.Confidence, v.ProfileHash, v.Dismissed, v.ScoredAt)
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
