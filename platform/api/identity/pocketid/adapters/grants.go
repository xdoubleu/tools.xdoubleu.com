package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
)

var _ pocketid.Grants = (*Grants)(nil)

// Grants keeps every person's grant next to their link, encrypted.
type Grants struct {
	db     postgres.DB
	sealer *crypto.Sealer
}

// NewGrants without a sealer stores nothing, so nobody can sign in.
func NewGrants(db postgres.DB, sealer *crypto.Sealer) *Grants {
	return &Grants{db: db, sealer: sealer}
}

// GrantOf returns userID's grant, or pocketid.ErrNoGrant.
func (g *Grants) GrantOf(
	ctx context.Context, userID string,
) (pocketid.StoredGrant, error) {
	var stored pocketid.StoredGrant
	if g.sealer == nil {
		return stored, errNoKey
	}
	var confirmed *time.Time
	err := g.db.QueryRow(ctx, `
		SELECT subject, sealed_grant, confirmed_at
		FROM auth.pocket_id_links
		WHERE user_id = $1 AND sealed_grant IS NOT NULL`, userID,
	).Scan(&stored.Subject, &stored.Sealed, &confirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return stored, pocketid.ErrNoGrant
	}
	if err != nil {
		return stored, err
	}
	if confirmed != nil {
		stored.ConfirmedAt = *confirmed
	}
	plain, err := g.sealer.Decrypt(stored.Sealed)
	if err != nil {
		return stored, err
	}
	return stored, json.Unmarshal(plain, &stored.Grant)
}

// SaveGrant replaces userID's grant. They must have a link.
func (g *Grants) SaveGrant(
	ctx context.Context, userID string, grant pocketid.Grant, confirmed time.Time,
) error {
	if g.sealer == nil {
		return errNoKey
	}
	//nolint:gosec // encrypted before it is stored
	plain, err := json.Marshal(grant)
	if err != nil {
		return err
	}
	sealed, err := g.sealer.Encrypt(plain)
	if err != nil {
		return err
	}
	tag, err := g.db.Exec(ctx, `
		UPDATE auth.pocket_id_links SET sealed_grant = $2, confirmed_at = $3
		WHERE user_id = $1`, userID, sealed, confirmed)
	if err == nil && tag.RowsAffected() == 0 {
		return pocketid.ErrNotLinked
	}
	return err
}

// ConfirmGrant writes down that Pocket ID answered at at.
func (g *Grants) ConfirmGrant(ctx context.Context, userID string, at time.Time) error {
	_, err := g.db.Exec(ctx, `
		UPDATE auth.pocket_id_links SET confirmed_at = $2
		WHERE user_id = $1`, userID, at)
	return err
}

// ForgetGrant removes stored, unless a new sign-in has replaced it.
func (g *Grants) ForgetGrant(
	ctx context.Context, userID string, stored pocketid.StoredGrant,
) error {
	_, err := g.db.Exec(ctx, `
		UPDATE auth.pocket_id_links SET sealed_grant = NULL, confirmed_at = NULL
		WHERE user_id = $1 AND sealed_grant = $2`, userID, stored.Sealed)
	return err
}

var errNoKey = errors.New("pocketid: no key to encrypt grants with")
