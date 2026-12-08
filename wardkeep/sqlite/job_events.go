package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

type jobEvents struct {
	db *sql.DB
}

const eventColumns = `job_id, seq, kind, payload, created_at`

func collectEvents(rows *sql.Rows) ([]models.JobEvent, error) {
	defer rows.Close()
	out := []models.JobEvent{}
	for rows.Next() {
		var e models.JobEvent
		var at int64
		if err := rows.Scan(&e.JobID, &e.Seq, &e.Kind, &e.Payload, &at); err != nil {
			return nil, err
		}
		e.CreatedAt = fromMicros(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Append stores events under the seq the runner gave them; one the job already has
// is ignored, so a retried batch adds nothing twice.
func (r *jobEvents) Append(
	ctx context.Context,
	jobID uuid.UUID,
	seqs []int32,
	kinds, payloads []string,
) error {
	return inTx(ctx, r.db, func(tx *sql.Tx) error {
		at := micros(now())
		for i, seq := range seqs {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO job_events (job_id, seq, kind, payload, created_at)
				VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (job_id, seq) DO NOTHING`,
				jobID, seq, kinds[i], payloads[i], at); err != nil {
				return storageErr(err)
			}
		}
		return nil
	})
}

// After lists a job's events with seq above afterSeq, oldest first.
func (r *jobEvents) After(
	ctx context.Context,
	jobID uuid.UUID,
	afterSeq, limit int,
) ([]models.JobEvent, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+eventColumns+` FROM job_events
		WHERE job_id = ? AND seq > ? ORDER BY seq LIMIT ?`, jobID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	return collectEvents(rows)
}

// Last lists a job's final limit events, oldest first.
func (r *jobEvents) Last(
	ctx context.Context,
	jobID uuid.UUID,
	limit int,
) ([]models.JobEvent, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+eventColumns+` FROM (
			SELECT `+eventColumns+` FROM job_events
			WHERE job_id = ? ORDER BY seq DESC LIMIT ?
		) ORDER BY seq`, jobID, limit)
	if err != nil {
		return nil, err
	}
	return collectEvents(rows)
}

// DeleteBefore removes events older than cutoff and returns how many.
func (r *jobEvents) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM job_events WHERE created_at < ?`, micros(cutoff))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
