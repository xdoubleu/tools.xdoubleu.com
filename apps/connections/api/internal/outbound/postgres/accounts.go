// Package postgres keeps the accounts, sealed.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/crypto"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/oauthconn"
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
	var account domain.Account
	row, err := sqlc.New(a.db).GetAccount(ctx, sqlc.GetAccountParams{
		Site: string(key.Site), PersonID: person(key.Person),
	})
	if err != nil {
		return account, notConnected(err)
	}
	account.Scopes = row.Scopes
	account.Token, err = a.open(sealed{
		access: row.AccessToken, refresh: row.RefreshToken,
		expiresAt: row.ExpiresAt,
	})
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
	return sqlc.New(a.db).SaveAccount(ctx, sqlc.SaveAccountParams{
		Site:         string(key.Site),
		PersonID:     person(key.Person),
		AccessToken:  row.access,
		RefreshToken: row.refresh,
		ExpiresAt:    row.expiresAt,
		Scopes:       account.Scopes,
		ConnectedBy:  by,
	})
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

	q := sqlc.New(tx)
	locked, err := q.LockAccount(ctx, sqlc.LockAccountParams{
		Site: string(key.Site), PersonID: person(key.Person),
	})
	if err != nil {
		return nil, notConnected(err)
	}
	row := sealed{
		access: locked.AccessToken, refresh: locked.RefreshToken,
		expiresAt: locked.ExpiresAt,
	}
	old, err := a.open(row)
	if err != nil {
		return nil, err
	}
	token, err := renew(ctx, old)
	if errors.Is(err, domain.ErrWithdrawn) {
		_, gone := q.DeleteAccount(ctx, sqlc.DeleteAccountParams{
			Site: string(key.Site), PersonID: person(key.Person),
		})
		return nil, errors.Join(err, gone, tx.Commit(ctx))
	}
	if err != nil {
		return nil, err
	}
	if row, err = a.seal(token); err != nil {
		return nil, err
	}
	if err = q.UpdateAccountToken(ctx, sqlc.UpdateAccountTokenParams{
		Site:         string(key.Site),
		PersonID:     person(key.Person),
		AccessToken:  row.access,
		RefreshToken: row.refresh,
		ExpiresAt:    row.expiresAt,
	}); err != nil {
		return nil, err
	}
	return token, tx.Commit(ctx)
}

// Remove deletes an account and returns its last token, or nil for one that
// can't be read any more.
func (a *Accounts) Remove(
	ctx context.Context, key domain.Key,
) (*oauth2.Token, error) {
	row, err := sqlc.New(a.db).RemoveAccount(ctx, sqlc.RemoveAccountParams{
		Site: string(key.Site), PersonID: person(key.Person),
	})
	if err != nil {
		return nil, notConnected(err)
	}
	token, err := a.open(sealed{
		access: row.AccessToken, refresh: row.RefreshToken,
		expiresAt: row.ExpiresAt,
	})
	if err != nil {
		return nil, nil //nolint:nilerr,nilnil // it is gone, which was the point
	}
	return token, nil
}

// List returns the accounts of who, or the platform's when that is empty.
func (a *Accounts) List(
	ctx context.Context, who string,
) ([]domain.Status, error) {
	rows, err := sqlc.New(a.db).ListAccounts(ctx, person(who))
	if err != nil {
		return nil, err
	}
	statuses := make([]domain.Status, 0, len(rows))
	for _, row := range rows {
		statuses = append(statuses, domain.Status{
			Site:        domain.Site(row.Site),
			Scopes:      row.Scopes,
			ConnectedAt: row.ConnectedAt.Time,
		})
	}
	return statuses, nil
}

// Personal returns whose accounts there are, without the platform's.
func (a *Accounts) Personal(ctx context.Context) ([]domain.Key, error) {
	rows, err := sqlc.New(a.db).PersonalAccounts(ctx)
	if err != nil {
		return nil, err
	}
	keys := make([]domain.Key, 0, len(rows))
	for _, row := range rows {
		var id string
		if row.PersonID != nil {
			id = *row.PersonID
		}
		keys = append(keys, domain.Key{
			Site: domain.Site(row.Site), Person: id,
		})
	}
	return keys, nil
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
