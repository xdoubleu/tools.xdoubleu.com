package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/wardkeep/models"
)

type runners struct {
	db *sql.DB
}

const runnerColumns = `id, name, created_by, created_at, pairing_expires_at,
	paired_at, last_seen, version, revoked_at, jobs_off`

func scanRunner(row rowScanner) (*models.Runner, error) {
	var r models.Runner
	var created int64
	var expires, paired, seen, revoked sql.NullInt64
	err := row.Scan(&r.ID, &r.Name, &r.CreatedBy, &created, &expires, &paired,
		&seen, &r.Version, &revoked, &r.JobsOff)
	if err != nil {
		return nil, storageErr(err)
	}
	r.CreatedAt = fromMicros(created)
	r.PairingExpiresAt, r.PairedAt = timePtr(expires), timePtr(paired)
	r.LastSeen, r.RevokedAt = timePtr(seen), timePtr(revoked)
	return &r, nil
}

// Create adds a runner waiting to pair. A runner that never paired and whose code
// ran out stops holding the one active slot; another active runner is a conflict.
func (r *runners) Create(
	ctx context.Context,
	name, createdBy, pairingHash string,
	expiresAt time.Time,
) (*models.Runner, error) {
	var out *models.Runner
	err := inTx(ctx, r.db, func(tx *sql.Tx) error {
		at := micros(now())
		if _, err := tx.ExecContext(ctx, `
			UPDATE runners SET revoked_at = ?
			WHERE revoked_at IS NULL AND token_hash IS NULL
				AND pairing_expires_at < ?`, at, at); err != nil {
			return err
		}
		var err error
		out, err = scanRunner(tx.QueryRowContext(ctx, `
			INSERT INTO runners
				(id, name, created_by, pairing_hash, pairing_expires_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?)
			RETURNING `+runnerColumns,
			uuid.New(), name, createdBy, pairingHash, micros(expiresAt), at))
		return err
	})
	return out, err
}

// Pair trades a valid, unused pairing code for the device token hash, so a code
// works once; an unknown, used, expired or revoked code is not found.
func (r *runners) Pair(
	ctx context.Context,
	pairingHash, tokenHash, version string,
) (*models.Runner, error) {
	at := micros(now())
	return scanRunner(r.db.QueryRowContext(ctx, `
		UPDATE runners SET
			token_hash = ?, version = ?, paired_at = ?, last_seen = ?,
			pairing_hash = NULL, pairing_expires_at = NULL
		WHERE pairing_hash = ? AND pairing_expires_at > ?
			AND token_hash IS NULL AND revoked_at IS NULL
		RETURNING `+runnerColumns,
		tokenHash, version, at, at, pairingHash, at))
}

// ByToken returns the active runner a device token hash belongs to.
func (r *runners) ByToken(
	ctx context.Context,
	tokenHash string,
) (*models.Runner, error) {
	return scanRunner(r.db.QueryRowContext(ctx, `
		SELECT `+runnerColumns+` FROM runners
		WHERE token_hash = ? AND revoked_at IS NULL`, tokenHash))
}

// Touch records that the runner was heard from; a runner revoked meanwhile is not
// found. An empty version keeps the last one; the repo allowlist is replaced only
// when the runner reported one.
func (r *runners) Touch(
	ctx context.Context,
	id uuid.UUID,
	version string,
	repos []string,
	reported bool,
) error {
	if repos == nil {
		repos = []string{}
	}
	list, err := json.Marshal(repos)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE runners
		SET last_seen = ?, version = COALESCE(NULLIF(?, ''), version),
			repos = CASE WHEN ? THEN ? ELSE repos END
		WHERE id = ? AND revoked_at IS NULL`,
		micros(now()), version, reported, string(list), id)
	if err != nil {
		return err
	}
	return needRow(res)
}

// SetMaxJobs records how many jobs the runner runs at once.
func (r *runners) SetMaxJobs(ctx context.Context, id uuid.UUID, maxJobs int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE runners SET max_jobs = ? WHERE id = ?`, maxJobs, id)
	return err
}

// SetJobsOff records why the runner's job loop is off; "" clears it.
func (r *runners) SetJobsOff(ctx context.Context, id uuid.UUID, reason string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE runners SET jobs_off = ? WHERE id = ?`, reason, id)
	return err
}

// List returns every runner, newest first, revoked ones included.
func (r *runners) List(ctx context.Context) ([]models.Runner, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+runnerColumns+` FROM runners ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.Runner{}
	for rows.Next() {
		runner, scanErr := scanRunner(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *runner)
	}
	return out, rows.Err()
}

// Revoke ends a runner; its token stops authenticating at once. Revoking a
// revoked runner keeps its first revoke time.
func (r *runners) Revoke(ctx context.Context, id uuid.UUID) (*models.Runner, error) {
	return scanRunner(r.db.QueryRowContext(ctx, `
		UPDATE runners SET revoked_at = COALESCE(revoked_at, ?)
		WHERE id = ?
		RETURNING `+runnerColumns, micros(now()), id))
}
