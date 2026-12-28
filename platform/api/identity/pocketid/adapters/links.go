package adapters

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
)

const uniqueViolation = "23505"

var _ pocketid.Links = (*Links)(nil)

// Links keeps which Pocket ID account belongs to which user.
type Links struct {
	db postgres.DB
}

// NewLinks reads and writes links in db.
func NewLinks(db postgres.DB) *Links {
	return &Links{db: db}
}

// UserFor returns the user who linked subject, or pocketid.ErrNotLinked.
func (l *Links) UserFor(ctx context.Context, subject string) (string, error) {
	var userID string
	err := l.db.QueryRow(ctx,
		`SELECT user_id FROM auth.pocket_id_links WHERE subject = $1`, subject,
	).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", pocketid.ErrNotLinked
	}
	return userID, err
}

// SubjectOf returns the Pocket ID account userID linked, or pocketid.ErrNotLinked.
func (l *Links) SubjectOf(ctx context.Context, userID string) (string, error) {
	var subject string
	err := l.db.QueryRow(ctx,
		`SELECT subject FROM auth.pocket_id_links WHERE user_id = $1`, userID,
	).Scan(&subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", pocketid.ErrNotLinked
	}
	return subject, err
}

// UsernameOf returns the Pocket ID username userID linked, or pocketid.ErrNotLinked.
func (l *Links) UsernameOf(ctx context.Context, userID string) (string, error) {
	var username string
	err := l.db.QueryRow(ctx,
		`SELECT username FROM auth.pocket_id_links WHERE user_id = $1`, userID,
	).Scan(&username)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", pocketid.ErrNotLinked
	}
	return username, err
}

// Link never replaces a link: the old one has to be removed first.
func (l *Links) Link(ctx context.Context, userID string, who pocketid.Identity) error {
	_, err := l.db.Exec(ctx, `
		INSERT INTO auth.pocket_id_links (user_id, subject, username)
		VALUES ($1, $2, $3)`, userID, who.Subject, who.Username)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return pocketid.ErrAlreadyLinked
	}
	return err
}

// Unlink removes userID's link, if any.
func (l *Links) Unlink(ctx context.Context, userID string) error {
	_, err := l.db.Exec(ctx,
		`DELETE FROM auth.pocket_id_links WHERE user_id = $1`, userID)
	return err
}
