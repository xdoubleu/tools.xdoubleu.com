package postgres

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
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
) ([]domain.BacklogVerdict, error) {
	return r.query(ctx, "removed_at IS NULL", subject, 0)
}

// Feedback returns the newest verdicts of subject's kept items and of items
// removed from their backlog, up to limit.
func (r *BacklogVerdictsRepository) Feedback(
	ctx context.Context,
	subject string,
	limit int,
) ([]domain.BacklogVerdict, error) {
	return r.query(ctx, "(dismissed OR removed_at IS NOT NULL) AND title <> ''",
		subject, limit)
}

// query reads subject's verdicts matching where, newest first when limited.
// The filter and order vary with the caller, so this query stays in Go.
func (r *BacklogVerdictsRepository) query(
	ctx context.Context,
	where, subject string,
	limit int,
) ([]domain.BacklogVerdict, error) {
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
	var out []domain.BacklogVerdict
	for rows.Next() {
		var v domain.BacklogVerdict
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
	verdicts []domain.BacklogVerdict,
	at time.Time,
) error {
	q := sqlc.New(r.db)
	for _, v := range verdicts {
		err := q.MarkBacklogVerdictRemoved(ctx, sqlc.MarkBacklogVerdictRemovedParams{
			Subject:   v.Subject,
			App:       v.App,
			ItemID:    v.ItemID,
			RemovedAt: &at,
		})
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
	verdicts []domain.BacklogVerdict,
) error {
	q := sqlc.New(r.db)
	for _, v := range verdicts {
		err := q.SaveBacklogVerdict(ctx, sqlc.SaveBacklogVerdictParams{
			Subject:     v.Subject,
			Scope:       v.Scope,
			Domain:      v.Domain,
			App:         v.App,
			ItemID:      v.ItemID,
			Title:       v.Title,
			Verdict:     v.Verdict,
			Reason:      v.Reason,
			Confidence:  int32(v.Confidence), //nolint:gosec // DB column is INT
			ProfileHash: v.ProfileHash,
			Dismissed:   v.Dismissed,
			ScoredAt:    v.ScoredAt,
		})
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
	done, err := sqlc.New(r.db).DismissBacklogVerdict(ctx,
		sqlc.DismissBacklogVerdictParams{
			Subject: subject,
			App:     app,
			ItemID:  itemID,
		})
	if err != nil {
		return false, postgres.PgxErrorToHTTPError(err)
	}
	return done == 1, nil
}
