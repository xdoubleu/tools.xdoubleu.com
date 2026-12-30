package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type JobEventsRepository struct {
	db postgres.DB
}

// Append stores events under the seq the runner gave them; one the job already
// has is ignored, so a retried batch adds nothing twice.
func (r *JobEventsRepository) Append(
	ctx context.Context,
	jobID uuid.UUID,
	seqs []int32,
	kinds, payloads []string,
) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO factory.job_events (job_id, seq, kind, payload)
		SELECT $1, t.seq, t.kind, t.payload
		FROM unnest($2::int[], $3::text[], $4::text[]) AS t(seq, kind, payload)
		ON CONFLICT (job_id, seq) DO NOTHING`, jobID, seqs, kinds, payloads)
	return postgres.PgxErrorToHTTPError(err)
}

func jobEventFromRow(row sqlc.FactoryJobEvent) domain.JobEvent {
	return domain.JobEvent{
		JobID:     row.JobID,
		Seq:       int(row.Seq),
		Kind:      row.Kind,
		Payload:   row.Payload,
		CreatedAt: row.CreatedAt.Time,
	}
}

// After lists a job's events with seq above afterSeq, oldest first.
func (r *JobEventsRepository) After(
	ctx context.Context,
	jobID uuid.UUID,
	afterSeq, limit int,
) ([]domain.JobEvent, error) {
	rows, err := sqlc.New(r.db).JobEventsAfter(ctx, sqlc.JobEventsAfterParams{
		JobID: jobID,
		Seq:   int32(afterSeq), //nolint:gosec // event sequence fits int32
		Limit: int32(limit),    //nolint:gosec // page size fits int32
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	out := make([]domain.JobEvent, 0, len(rows))
	for _, row := range rows {
		out = append(out, jobEventFromRow(row))
	}
	return out, nil
}

// Last lists a job's final limit events, oldest first.
func (r *JobEventsRepository) Last(
	ctx context.Context,
	jobID uuid.UUID,
	limit int,
) ([]domain.JobEvent, error) {
	rows, err := sqlc.New(r.db).LastJobEvents(ctx, sqlc.LastJobEventsParams{
		JobID: jobID,
		Limit: int32(limit), //nolint:gosec // page size fits int32
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	out := make([]domain.JobEvent, 0, len(rows))
	for _, row := range rows {
		out = append(out, jobEventFromRow(row))
	}
	return out, nil
}

// DeleteBefore removes events older than cutoff and returns how many.
func (r *JobEventsRepository) DeleteBefore(
	ctx context.Context,
	cutoff time.Time,
) (int64, error) {
	n, err := sqlc.New(r.db).DeleteJobEventsBefore(
		ctx, pgtype.Timestamptz{Time: cutoff, Valid: true, InfinityModifier: pgtype.Finite},
	)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return n, nil
}
