package sqlite

import (
	"context"
	"database/sql"
)

// settings holds the board-wide switches: the one board_settings row.
type settings struct {
	db *sql.DB
}

func (s *settings) PickupPaused(ctx context.Context) (bool, error) {
	var v bool
	err := s.db.QueryRowContext(ctx,
		`SELECT pickup_paused FROM board_settings`).Scan(&v)
	return v, storageErr(err)
}

func (s *settings) ImageDigest(ctx context.Context) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx,
		`SELECT image_digest FROM board_settings`).Scan(&v)
	return v, storageErr(err)
}

func (s *settings) PathRulesBackfilled(ctx context.Context) (bool, error) {
	var v bool
	err := s.db.QueryRowContext(ctx,
		`SELECT path_rules_backfilled FROM board_settings`).Scan(&v)
	return v, storageErr(err)
}

func (s *settings) SetPickupPaused(ctx context.Context, paused bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE board_settings SET pickup_paused = ?`, paused)
	return err
}

func (s *settings) SetImageDigest(ctx context.Context, digest string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE board_settings SET image_digest = ?`, digest)
	return err
}

func (s *settings) SetPathRulesBackfilled(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE board_settings SET path_rules_backfilled = 1`)
	return err
}
