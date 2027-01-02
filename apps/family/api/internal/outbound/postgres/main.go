// Package postgres stores families in the "family" schema.
package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/family/api/internal/domain"
	"tools.xdoubleu.com/apps/family/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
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
	row, err := sqlc.New(r.db).FindFamily(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Family{ID: uuid.Nil, Members: nil}, false, nil
	}
	if err != nil {
		return domain.Family{ID: uuid.Nil, Members: nil}, false, err
	}
	return domain.Family{ID: row.FamilyID, Members: row.Members}, true, nil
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
	if err = sqlc.New(tx).LockMembers(ctx); err != nil {
		return err
	}
	if err = do(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func newFamily(ctx context.Context, tx pgx.Tx) (uuid.UUID, error) {
	return sqlc.New(tx).InsertFamily(ctx)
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
	q := sqlc.New(tx)
	row, err := q.GetMembership(ctx, userID)
	if !errors.Is(err, pgx.ErrNoRows) {
		if err != nil {
			return membership{}, err
		}
		return membership{
			familyID: row.FamilyID,
			aloneID:  row.AloneFamilyID,
			alone:    row.Alone.Bool,
		}, nil
	}
	m := membership{familyID: uuid.Nil, aloneID: nil, alone: true}
	if m.familyID, err = newFamily(ctx, tx); err != nil {
		return m, err
	}
	err = q.InsertMember(ctx, sqlc.InsertMemberParams{
		UserID:   userID,
		FamilyID: m.familyID,
	})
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
	q := sqlc.New(tx)
	if err := q.DeleteInvitesFromUser(ctx, userID); err != nil {
		return err
	}
	return q.MoveMember(ctx, sqlc.MoveMemberParams{
		UserID:        userID,
		FamilyID:      to,
		AloneFamilyID: aloneID,
	})
}
