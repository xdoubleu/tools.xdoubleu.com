package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/family/api/internal/domain"
	"tools.xdoubleu.com/apps/family/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// Sent returns the open invites to the family of a person.
func (r *Repository) Sent(
	ctx context.Context, userID string,
) ([]domain.Invite, error) {
	rows, err := sqlc.New(r.db).SentInvites(ctx, userID)
	if err != nil {
		return nil, err
	}
	invites := make([]domain.Invite, 0, len(rows))
	for _, row := range rows {
		invites = append(invites, domain.Invite{
			ID: row.ID, FromUserID: row.FromUserID, Email: row.Email,
		})
	}
	return invites, nil
}

// Received returns the open invites for an email address.
func (r *Repository) Received(
	ctx context.Context, email string,
) ([]domain.Invite, error) {
	rows, err := sqlc.New(r.db).ReceivedInvites(ctx, email)
	if err != nil {
		return nil, err
	}
	invites := make([]domain.Invite, 0, len(rows))
	for _, row := range rows {
		invites = append(invites, domain.Invite{
			ID: row.ID, FromUserID: row.FromUserID, Email: row.Email,
		})
	}
	return invites, nil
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
		q := sqlc.New(tx)
		others, err := q.CountOtherInvites(ctx, sqlc.CountOtherInvitesParams{
			FamilyID: m.familyID,
			Email:    email,
		})
		if err != nil {
			return err
		}
		if others >= int64(limit) {
			return domain.ErrTooManyInvites
		}
		return q.InsertInvite(ctx, sqlc.InsertInviteParams{
			FamilyID:   m.familyID,
			FromUserID: userID,
			Email:      email,
		})
	})
}

// Withdraw removes an invite to the family of a person, whoever sent it.
func (r *Repository) Withdraw(
	ctx context.Context, userID string, id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteInviteForMember(
		ctx, sqlc.DeleteInviteForMemberParams{ID: id, UserID: userID},
	)
	if err == nil && done == 0 {
		return database.ErrResourceNotFound
	}
	return err
}

// Decline removes an invite for an email address.
func (r *Repository) Decline(
	ctx context.Context, email string, id uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteInviteForEmail(
		ctx, sqlc.DeleteInviteForEmailParams{ID: id, Email: email},
	)
	if err == nil && done == 0 {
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
		q := sqlc.New(tx)
		to, err := q.AcceptInvite(ctx, sqlc.AcceptInviteParams{
			ID: id, Email: email,
		})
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
