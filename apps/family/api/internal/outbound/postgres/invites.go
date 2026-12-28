package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/family/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// Sent returns the open invites to the family of a person.
func (r *Repository) Sent(
	ctx context.Context, userID string,
) ([]domain.Invite, error) {
	return r.invites(ctx, `
		SELECT i.id, i.from_user_id, i.email
		FROM family.invites i
		JOIN family.members me ON me.family_id = i.family_id
		WHERE me.user_id = $1
		ORDER BY i.created_at, i.id`, userID)
}

// Received returns the open invites for an email address.
func (r *Repository) Received(
	ctx context.Context, email string,
) ([]domain.Invite, error) {
	return r.invites(ctx, `
		SELECT id, from_user_id, email FROM family.invites
		WHERE email = $1
		ORDER BY created_at, id`, email)
}

func (r *Repository) invites(
	ctx context.Context, query, arg string,
) ([]domain.Invite, error) {
	rows, err := r.db.Query(ctx, query, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Invite])
}

// Invite adds an invite to the family of a person, which has at most limit open.
// Inviting the same address again changes nothing.
func (r *Repository) Invite(
	ctx context.Context, userID, email string, limit int,
) error {
	return r.change(ctx, func(tx pgx.Tx) error {
		m, err := familyOf(ctx, tx, userID)
		if err != nil {
			return err
		}
		var others int
		err = tx.QueryRow(ctx, `
			SELECT count(*) FROM family.invites
			WHERE family_id = $1 AND email <> $2`, m.familyID, email,
		).Scan(&others)
		if err != nil {
			return err
		}
		if others >= limit {
			return domain.ErrTooManyInvites
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO family.invites (family_id, from_user_id, email)
			VALUES ($1, $2, $3)
			ON CONFLICT (family_id, email) DO NOTHING`,
			m.familyID, userID, email)
		return err
	})
}

// Withdraw removes an invite to the family of a person, whoever sent it.
func (r *Repository) Withdraw(
	ctx context.Context, userID string, id uuid.UUID,
) error {
	return r.remove(ctx, `
		DELETE FROM family.invites i USING family.members me
		WHERE i.id = $1 AND me.user_id = $2 AND me.family_id = i.family_id`,
		id, userID)
}

// Decline removes an invite for an email address.
func (r *Repository) Decline(
	ctx context.Context, email string, id uuid.UUID,
) error {
	return r.remove(ctx, `
		DELETE FROM family.invites WHERE id = $1 AND email = $2`, id, email)
}

func (r *Repository) remove(
	ctx context.Context, query string, id uuid.UUID, whose string,
) error {
	done, err := r.db.Exec(ctx, query, id, whose)
	if err == nil && done.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return err
}

// Accept uses up an invite for email and moves the person to its family. They
// leave the one they are in.
func (r *Repository) Accept(
	ctx context.Context, userID, email string, id uuid.UUID,
) error {
	return r.change(ctx, func(tx pgx.Tx) error {
		var to uuid.UUID
		err := tx.QueryRow(ctx, `
			DELETE FROM family.invites WHERE id = $1 AND email = $2
			RETURNING family_id`, id, email,
		).Scan(&to)
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
		m, err := familyOf(ctx, tx, userID)
		if err != nil || m.familyID == to {
			return err
		}
		if m.alone {
			m.aloneID = &m.familyID
		}
		return move(ctx, tx, userID, to, m.aloneID)
	})
}
