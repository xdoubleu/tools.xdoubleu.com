package push

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//go:embed migrations/00001_init.sql
var migration string

// PostgresStore keeps subscriptions in the push schema of an app's database.
type PostgresStore struct{ db postgres.DB }

// NewPostgresStore returns the store on db.
func NewPostgresStore(db postgres.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// Migrate creates the push schema and its table.
func Migrate(ctx context.Context, db postgres.DB) error {
	if _, err := db.Exec(ctx, migration); err != nil {
		return fmt.Errorf("push migration: %w", err)
	}
	return nil
}

// Save inserts or updates the subscription of a user at an endpoint.
func (s *PostgresStore) Save(ctx context.Context, sub Subscription) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO push.subscriptions (user_id, endpoint, p256dh, auth)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, endpoint) DO UPDATE SET
			p256dh = EXCLUDED.p256dh,
			auth = EXCLUDED.auth
	`, sub.UserID, sub.Endpoint, sub.P256dh, sub.Auth)
	return err
}

// Delete removes the subscription of userID at endpoint.
func (s *PostgresStore) Delete(ctx context.Context, userID, endpoint string) error {
	_, err := s.db.Exec(ctx, `
		DELETE FROM push.subscriptions WHERE user_id = $1 AND endpoint = $2
	`, userID, endpoint)
	return err
}

// ListAll returns every subscription of the instance.
func (s *PostgresStore) ListAll(ctx context.Context) ([]Subscription, error) {
	rows, err := s.db.Query(ctx, `
		SELECT user_id, endpoint, p256dh, auth, created_at
		FROM push.subscriptions ORDER BY created_at
	`)
	if err != nil {
		return nil, err
	}
	var subs []Subscription
	var sub Subscription
	_, err = pgx.ForEachRow(rows, []any{
		&sub.UserID, &sub.Endpoint, &sub.P256dh, &sub.Auth, &sub.CreatedAt,
	}, func() error {
		subs = append(subs, sub)
		return nil
	})
	return subs, err
}

// List returns every subscription of userID.
func (s *PostgresStore) List(
	ctx context.Context, userID string,
) ([]Subscription, error) {
	rows, err := s.db.Query(ctx, `
		SELECT user_id, endpoint, p256dh, auth, created_at
		FROM push.subscriptions WHERE user_id = $1 ORDER BY created_at
	`, userID)
	if err != nil {
		return nil, err
	}
	var subs []Subscription
	var sub Subscription
	_, err = pgx.ForEachRow(rows, []any{
		&sub.UserID, &sub.Endpoint, &sub.P256dh, &sub.Auth, &sub.CreatedAt,
	}, func() error {
		subs = append(subs, sub)
		return nil
	})
	return subs, err
}
