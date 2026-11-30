// Package repositories stores polls in the "polls" schema.
package repositories

import (
	"context"
	"crypto/subtle"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/polls/internal/models"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

type Repository struct {
	db postgres.DB
}

func New(db postgres.DB) *Repository {
	return &Repository{db: db}
}

// CreatePoll stores the poll and its options in one transaction.
func (r *Repository) CreatePoll(
	ctx context.Context,
	ownerID, title, token string,
	hideParticipants bool,
	closesAt *time.Time,
	startTimes []time.Time,
) (models.Poll, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return models.Poll{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var p models.Poll
	err = tx.QueryRow(ctx, `
		INSERT INTO polls.polls (
			owner_user_id, title, share_token, hide_participants, closes_at
		)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, title, share_token, hide_participants, created_at,
			closes_at, closed_at`,
		ownerID, title, token, hideParticipants, closesAt,
	).Scan(
		&p.ID, &p.Title, &p.ShareToken, &p.HideParticipants, &p.CreatedAt,
		&p.ClosesAt, &p.ClosedAt,
	)
	if err != nil {
		return models.Poll{}, postgres.PgxErrorToHTTPError(err)
	}
	for _, at := range startTimes {
		var o models.Option
		err = tx.QueryRow(ctx, `
			INSERT INTO polls.options (poll_id, starts_at) VALUES ($1, $2)
			RETURNING id::text, starts_at`, p.ID, at,
		).Scan(&o.ID, &o.StartsAt)
		if err != nil {
			return models.Poll{}, postgres.PgxErrorToHTTPError(err)
		}
		p.Options = append(p.Options, o)
	}
	if err = tx.Commit(ctx); err != nil {
		return models.Poll{}, err
	}
	return p, nil
}

// SetDeadline sets or, with nil, clears the owner's poll deadline.
func (r *Repository) SetDeadline(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
	closesAt *time.Time,
) error {
	return r.updateOwned(ctx, `
		UPDATE polls.polls SET closes_at = $3 WHERE id = $1 AND owner_user_id = $2`,
		id, ownerID, closesAt)
}

// ClosePoll closes the owner's poll now; closing again keeps the first time.
func (r *Repository) ClosePoll(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
) error {
	return r.updateOwned(ctx, `
		UPDATE polls.polls SET closed_at = COALESCE(closed_at, now())
		WHERE id = $1 AND owner_user_id = $2`, id, ownerID)
}

func (r *Repository) updateOwned(
	ctx context.Context,
	query string,
	args ...any,
) error {
	tag, err := r.db.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}

// ListPolls returns the owner's polls, newest first, with options and vote
// counts but no votes.
func (r *Repository) ListPolls(
	ctx context.Context,
	ownerID string,
) ([]models.Poll, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id::text, p.title, p.share_token, p.hide_participants, p.created_at,
			p.closes_at, p.closed_at,
			(SELECT count(*) FROM polls.votes v WHERE v.poll_id = p.id)
		FROM polls.polls p
		WHERE p.owner_user_id = $1
		ORDER BY p.created_at DESC, p.id`, ownerID)
	if err != nil {
		return nil, err
	}
	polls, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Poll, error) {
		var p models.Poll
		scanErr := row.Scan(
			&p.ID, &p.Title, &p.ShareToken, &p.HideParticipants, &p.CreatedAt,
			&p.ClosesAt, &p.ClosedAt, &p.VoteCount,
		)
		return p, scanErr
	})
	if err != nil {
		return nil, err
	}
	for i := range polls {
		if polls[i].Options, err = r.options(ctx, polls[i].ID); err != nil {
			return nil, err
		}
	}
	return polls, nil
}

// GetPoll returns the owner's poll with options and votes.
func (r *Repository) GetPoll(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
) (models.Poll, error) {
	return r.loadPoll(ctx, "p.id = $1 AND p.owner_user_id = $2", id, ownerID)
}

// GetPollByToken returns the poll behind a share token with options and votes.
func (r *Repository) GetPollByToken(
	ctx context.Context,
	token string,
) (models.Poll, error) {
	return r.loadPoll(ctx, "p.share_token = $1", token)
}

func (r *Repository) loadPoll(
	ctx context.Context,
	where string,
	args ...any,
) (models.Poll, error) {
	var p models.Poll
	err := r.db.QueryRow(ctx, `
		SELECT p.id::text, p.title, p.share_token, p.hide_participants, p.created_at,
			p.closes_at, p.closed_at
		FROM polls.polls p WHERE `+where, args...,
	).Scan(
		&p.ID, &p.Title, &p.ShareToken, &p.HideParticipants, &p.CreatedAt,
		&p.ClosesAt, &p.ClosedAt,
	)
	if err != nil {
		return models.Poll{}, postgres.PgxErrorToHTTPError(err)
	}
	if p.Options, err = r.options(ctx, p.ID); err != nil {
		return models.Poll{}, err
	}
	if p.Votes, err = r.votes(ctx, p.ID); err != nil {
		return models.Poll{}, err
	}
	p.VoteCount = len(p.Votes)
	return p, nil
}

func (r *Repository) options(
	ctx context.Context,
	pollID string,
) ([]models.Option, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, starts_at FROM polls.options
		WHERE poll_id = $1 ORDER BY starts_at, id`, pollID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Option, error) {
		var o models.Option
		scanErr := row.Scan(&o.ID, &o.StartsAt)
		return o, scanErr
	})
}

func (r *Repository) votes(
	ctx context.Context,
	pollID string,
) ([]models.Vote, error) {
	rows, err := r.db.Query(ctx, `
		SELECT v.id::text, v.name, a.option_id::text, a.answer
		FROM polls.votes v
		LEFT JOIN polls.vote_answers a ON a.vote_id = v.id
		LEFT JOIN polls.options o ON o.id = a.option_id
		WHERE v.poll_id = $1
		ORDER BY v.created_at, v.id, o.starts_at`, pollID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	votes := []models.Vote{}
	for rows.Next() {
		var id, name string
		var optionID, answer *string
		if err = rows.Scan(&id, &name, &optionID, &answer); err != nil {
			return nil, err
		}
		if len(votes) == 0 || votes[len(votes)-1].ID != id {
			votes = append(votes, models.Vote{ID: id, Name: name, Answers: nil})
		}
		if optionID != nil && answer != nil {
			last := &votes[len(votes)-1]
			last.Answers = append(last.Answers, models.VoteAnswer{
				OptionID: *optionID, Answer: models.Answer(*answer),
			})
		}
	}
	return votes, rows.Err()
}

// CreateVote stores a vote on the poll unless it already holds maxVotes.
// Answers must cover the poll's own options; the caller checks that.
func (r *Repository) CreateVote(
	ctx context.Context,
	pollID uuid.UUID,
	name, secretHash string,
	answers []models.VoteAnswer,
	maxVotes int,
) (models.Vote, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return models.Vote{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Locking the poll row serialises concurrent votes, so the cap holds.
	var count int
	err = tx.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM polls.votes WHERE poll_id = p.id)
		FROM polls.polls p WHERE p.id = $1 FOR UPDATE`, pollID).Scan(&count)
	if err != nil {
		return models.Vote{}, postgres.PgxErrorToHTTPError(err)
	}
	if count >= maxVotes {
		return models.Vote{}, models.ErrPollFull
	}

	var v models.Vote
	err = tx.QueryRow(ctx, `
		INSERT INTO polls.votes (poll_id, name, secret_hash) VALUES ($1, $2, $3)
		RETURNING id::text, name`, pollID, name, secretHash,
	).Scan(&v.ID, &v.Name)
	if err != nil {
		return models.Vote{}, postgres.PgxErrorToHTTPError(err)
	}
	if err = insertAnswers(ctx, tx, v.ID, answers); err != nil {
		return models.Vote{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return models.Vote{}, err
	}
	v.Answers = answers
	return v, nil
}

// UpdateVote replaces a vote's name and answers when secretHash matches the
// stored one; any other outcome is ErrResourceNotFound or models.ErrWrongSecret.
func (r *Repository) UpdateVote(
	ctx context.Context,
	pollID, voteID uuid.UUID,
	secretHash, name string,
	answers []models.VoteAnswer,
) (models.Vote, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return models.Vote{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var stored string
	err = tx.QueryRow(ctx, `
		SELECT secret_hash FROM polls.votes
		WHERE id = $1 AND poll_id = $2 FOR UPDATE`, voteID, pollID).Scan(&stored)
	if err != nil {
		return models.Vote{}, postgres.PgxErrorToHTTPError(err)
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(secretHash)) != 1 {
		return models.Vote{}, models.ErrWrongSecret
	}
	if _, err = tx.Exec(ctx, `
		UPDATE polls.votes SET name = $2, updated_at = now() WHERE id = $1`,
		voteID, name); err != nil {
		return models.Vote{}, err
	}
	if _, err = tx.Exec(ctx,
		`DELETE FROM polls.vote_answers WHERE vote_id = $1`, voteID); err != nil {
		return models.Vote{}, err
	}
	if err = insertAnswers(ctx, tx, voteID.String(), answers); err != nil {
		return models.Vote{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return models.Vote{}, err
	}
	return models.Vote{ID: voteID.String(), Name: name, Answers: answers}, nil
}

func insertAnswers(
	ctx context.Context,
	tx pgx.Tx,
	voteID string,
	answers []models.VoteAnswer,
) error {
	for _, a := range answers {
		if _, err := tx.Exec(ctx, `
			INSERT INTO polls.vote_answers (vote_id, option_id, answer)
			VALUES ($1, $2, $3)`, voteID, a.OptionID, string(a.Answer)); err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}
	return nil
}
