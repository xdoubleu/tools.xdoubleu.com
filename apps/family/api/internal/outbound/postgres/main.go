// Package postgres stores families in the "family" schema.
package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/family/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// Repository reads and changes families.
type Repository struct {
	db postgres.DB
}

// New returns the repository on db.
func New(db postgres.DB) *Repository {
	return &Repository{db: db}
}

// Find returns the family of a person; ok is false for someone who has none yet.
func (r *Repository) Find(
	ctx context.Context, userID string,
) (domain.Family, bool, error) {
	var found domain.Family
	err := r.db.QueryRow(ctx, `
		SELECT me.family_id,
			array_agg(member.user_id ORDER BY member.joined_at, member.user_id)
		FROM family.members me
		JOIN family.members member ON member.family_id = me.family_id
		WHERE me.user_id = $1
		GROUP BY me.family_id`, userID,
	).Scan(&found.ID, &found.Members)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, false, nil
	}
	return found, err == nil, err
}

// Ensure gives a person who has no family yet one of their own.
func (r *Repository) Ensure(ctx context.Context, userID string) error {
	return r.change(ctx, func(tx pgx.Tx) error {
		_, err := familyOf(ctx, tx, userID)
		return err
	})
}

// change runs one change to who is in which family. They go one at a time, so
// none works with a membership that another is changing. Reading goes on.
func (r *Repository) change(ctx context.Context, do func(pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx,
		"LOCK TABLE family.members IN SHARE ROW EXCLUSIVE MODE")
	if err != nil {
		return err
	}
	if err = do(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func newFamily(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx,
		"INSERT INTO family.families DEFAULT VALUES RETURNING id").Scan(&id)
	return id, err
}

// membership is where a person is now.
type membership struct {
	familyID uuid.UUID
	// aloneID is the family they were alone in before.
	aloneID *uuid.UUID
	// alone is whether nobody else is in familyID.
	alone bool
}

// familyOf returns the membership of a person, after making one if needed.
func familyOf(
	ctx context.Context, tx pgx.Tx, userID string,
) (membership, error) {
	var m membership
	err := tx.QueryRow(ctx, `
		SELECT me.family_id, me.alone_family_id, NOT EXISTS (
			SELECT 1 FROM family.members other
			WHERE other.family_id = me.family_id AND other.user_id <> me.user_id
		)
		FROM family.members me WHERE me.user_id = $1`, userID,
	).Scan(&m.familyID, &m.aloneID, &m.alone)
	if !errors.Is(err, pgx.ErrNoRows) {
		return m, err
	}
	m.alone = true
	if m.familyID, err = newFamily(ctx, tx); err != nil {
		return m, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO family.members (user_id, family_id) VALUES ($1, $2)`,
		userID, m.familyID)
	return m, err
}

// Leave takes a person out of a family with others, back to the one they had to
// themselves before. Someone who is alone stays where they are.
func (r *Repository) Leave(ctx context.Context, userID string) error {
	return r.change(ctx, func(tx pgx.Tx) error {
		m, err := familyOf(ctx, tx, userID)
		if err != nil || m.alone {
			return err
		}
		var next uuid.UUID
		if m.aloneID != nil {
			next = *m.aloneID
		} else if next, err = newFamily(ctx, tx); err != nil {
			return err
		}
		return move(ctx, tx, userID, next, nil)
	})
}

// move puts a person in another family. Their invites were for the old one, and
// would let people in there whom they no longer speak for.
func move(
	ctx context.Context, tx pgx.Tx,
	userID string, to uuid.UUID, aloneID *uuid.UUID,
) error {
	_, err := tx.Exec(ctx,
		"DELETE FROM family.invites WHERE from_user_id = $1", userID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE family.members
		SET family_id = $2, alone_family_id = $3, joined_at = now()
		WHERE user_id = $1`, userID, to, aloneID)
	return err
}
