// Package postgres keeps the accounts, sealed.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/oauthconn"
)

// Accounts are the rows of connections.accounts.
type Accounts struct {
	db     postgres.DB
	sealer *crypto.Sealer
}

// New returns the accounts in db, sealed with sealer.
func New(db postgres.DB, sealer *crypto.Sealer) *Accounts {
	return &Accounts{db: db, sealer: sealer}
}

type sealed struct {
	access, refresh []byte
	expiresAt       *time.Time
}

func (a *Accounts) open(row sealed) (*oauth2.Token, error) {
	return oauthconn.UnsealToken(a.sealer, row.access, row.refresh, row.expiresAt)
}

func (a *Accounts) seal(token *oauth2.Token) (sealed, error) {
	access, refresh, err := oauthconn.SealToken(a.sealer, token)
	row := sealed{access: access, refresh: refresh, expiresAt: nil}
	if !token.Expiry.IsZero() {
		row.expiresAt = &token.Expiry
	}
	return row, err
}

// Get returns an account, or domain.ErrNotConnected.
func (a *Accounts) Get(
	ctx context.Context, key domain.Key,
) (domain.Account, error) {
	var (
		row     sealed
		account domain.Account
	)
	err := a.db.QueryRow(ctx, `
		SELECT access_token, refresh_token, expires_at, scopes
		FROM connections.accounts
		WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2
	`, key.Site, person(key.Person)).Scan(
		&row.access, &row.refresh, &row.expiresAt, &account.Scopes,
	)
	if err != nil {
		return account, notConnected(err)
	}
	account.Token, err = a.open(row)
	return account, err
}

// Save stores an account, in place of the one that was there.
func (a *Accounts) Save(
	ctx context.Context, key domain.Key, account domain.Account, by string,
) error {
	row, err := a.seal(account.Token)
	if err != nil {
		return err
	}
	_, err = a.db.Exec(ctx, `
		INSERT INTO connections.accounts (
			site, person_id, access_token, refresh_token, expires_at, scopes,
			connected_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (site, person_id) DO UPDATE SET
			access_token = EXCLUDED.access_token,
			refresh_token = EXCLUDED.refresh_token,
			expires_at = EXCLUDED.expires_at,
			scopes = EXCLUDED.scopes,
			connected_by = EXCLUDED.connected_by,
			connected_at = now()
	`, key.Site, person(key.Person), row.access, row.refresh, row.expiresAt,
		account.Scopes, by)
	return err
}

// Renew replaces the token by what renew makes of it. The row stays locked: a
// service may refuse a renewal that is used twice, and a disconnect waits for
// the new token, to cancel that one.
func (a *Accounts) Renew(
	ctx context.Context, key domain.Key,
	renew func(context.Context, *oauth2.Token) (*oauth2.Token, error),
) (*oauth2.Token, error) {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var row sealed
	err = tx.QueryRow(ctx, `
		SELECT access_token, refresh_token, expires_at
		FROM connections.accounts
		WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2
		FOR UPDATE
	`, key.Site, person(key.Person)).Scan(&row.access, &row.refresh, &row.expiresAt)
	if err != nil {
		return nil, notConnected(err)
	}
	old, err := a.open(row)
	if err != nil {
		return nil, err
	}
	token, err := renew(ctx, old)
	if errors.Is(err, domain.ErrWithdrawn) {
		_, gone := tx.Exec(ctx, `
			DELETE FROM connections.accounts
			WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2
		`, key.Site, person(key.Person))
		return nil, errors.Join(err, gone, tx.Commit(ctx))
	}
	if err != nil {
		return nil, err
	}
	if row, err = a.seal(token); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `
		UPDATE connections.accounts
		SET access_token = $3, refresh_token = $4, expires_at = $5
		WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2
	`, key.Site, person(key.Person), row.access, row.refresh, row.expiresAt,
	); err != nil {
		return nil, err
	}
	return token, tx.Commit(ctx)
}

// Remove deletes an account and returns its last token, or nil for one that
// can't be read any more.
func (a *Accounts) Remove(
	ctx context.Context, key domain.Key,
) (*oauth2.Token, error) {
	var row sealed
	err := a.db.QueryRow(ctx, `
		DELETE FROM connections.accounts
		WHERE site = $1 AND person_id IS NOT DISTINCT FROM $2
		RETURNING access_token, refresh_token, expires_at
	`, key.Site, person(key.Person)).Scan(&row.access, &row.refresh, &row.expiresAt)
	if err != nil {
		return nil, notConnected(err)
	}
	token, err := a.open(row)
	if err != nil {
		return nil, nil //nolint:nilerr,nilnil // it is gone, which was the point
	}
	return token, nil
}

// List returns the accounts of who, or the platform's when that is empty.
func (a *Accounts) List(
	ctx context.Context, who string,
) ([]domain.Status, error) {
	rows, err := a.db.Query(ctx, `
		SELECT site, scopes, connected_at
		FROM connections.accounts
		WHERE person_id IS NOT DISTINCT FROM $1
	`, person(who))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Status])
}

// Personal returns whose accounts there are, without the platform's.
func (a *Accounts) Personal(ctx context.Context) ([]domain.Key, error) {
	rows, err := a.db.Query(ctx, `
		SELECT site, person_id
		FROM connections.accounts
		WHERE person_id IS NOT NULL
		ORDER BY person_id, site
	`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Key])
}

// person is NULL for the platform.
func person(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

func notConnected(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotConnected
	}
	return err
}
