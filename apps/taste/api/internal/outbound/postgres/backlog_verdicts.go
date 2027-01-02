package postgres

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	"tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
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
	rows, err := sqlc.New(r.db).ListBacklogVerdicts(ctx, subject)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.BacklogVerdict
	for _, row := range rows {
		out = append(out, domain.BacklogVerdict{
			Subject: row.Subject, Scope: row.Scope, Domain: row.Domain,
			App: row.App, ItemID: row.ItemID, Title: row.Title,
			Verdict: row.Verdict, Reason: row.Reason,
			Confidence: int(row.Confidence), ProfileHash: row.ProfileHash,
			Dismissed: row.Dismissed, ScoredAt: row.ScoredAt,
			RemovedAt: row.RemovedAt,
		})
	}
	return out, nil
}

// Feedback returns the newest verdicts of subject's kept items and of items
// removed from their backlog, up to limit.
func (r *BacklogVerdictsRepository) Feedback(
	ctx context.Context,
	subject string,
	limit int,
) ([]domain.BacklogVerdict, error) {
	rows, err := sqlc.New(r.db).FeedbackBacklogVerdicts(
		ctx, sqlc.FeedbackBacklogVerdictsParams{
			Subject: subject,
			Limit:   int32(limit), //nolint:gosec // small caller limit
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	var out []domain.BacklogVerdict
	for _, row := range rows {
		out = append(out, domain.BacklogVerdict{
			Subject: row.Subject, Scope: row.Scope, Domain: row.Domain,
			App: row.App, ItemID: row.ItemID, Title: row.Title,
			Verdict: row.Verdict, Reason: row.Reason,
			Confidence: int(row.Confidence), ProfileHash: row.ProfileHash,
			Dismissed: row.Dismissed, ScoredAt: row.ScoredAt,
			RemovedAt: row.RemovedAt,
		})
	}
	return out, nil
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
