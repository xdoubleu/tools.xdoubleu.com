// Package postgres stores polls in the "polls" schema.
package postgres

import (
	"context"
	"crypto/subtle"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
	"tools.xdoubleu.com/apps/polls/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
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
) (domain.Poll, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Poll{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlc.New(tx)
	row, err := q.CreatePoll(ctx, sqlc.CreatePollParams{
		OwnerUserID:      ownerID,
		Title:            title,
		ShareToken:       token,
		HideParticipants: hideParticipants,
		ClosesAt:         closesAt,
	})
	if err != nil {
		return domain.Poll{}, postgres.PgxErrorToHTTPError(err)
	}
	p := domain.Poll{
		ID:               row.ID,
		Title:            row.Title,
		ShareToken:       row.ShareToken,
		Options:          nil,
		Votes:            nil,
		VoteCount:        0,
		HideParticipants: row.HideParticipants,
		CreatedAt:        row.CreatedAt,
		ClosesAt:         row.ClosesAt,
		ClosedAt:         row.ClosedAt,
	}
	pollID, err := uuid.Parse(p.ID)
	if err != nil {
		return domain.Poll{}, err
	}
	for _, at := range startTimes {
		opt, optErr := q.CreateOption(ctx, sqlc.CreateOptionParams{
			PollID:   pollID,
			StartsAt: at,
		})
		if optErr != nil {
			return domain.Poll{}, postgres.PgxErrorToHTTPError(optErr)
		}
		p.Options = append(p.Options, domain.Option{ID: opt.ID, StartsAt: opt.StartsAt})
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Poll{}, err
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
	rows, err := sqlc.New(r.db).SetDeadline(ctx, sqlc.SetDeadlineParams{
		ID:          id,
		OwnerUserID: ownerID,
		ClosesAt:    closesAt,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}

// ClosePoll closes the owner's poll now; closing again keeps the first time.
func (r *Repository) ClosePoll(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
) error {
	rows, err := sqlc.New(r.db).ClosePoll(ctx, sqlc.ClosePollParams{
		ID:          id,
		OwnerUserID: ownerID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return postgres.PgxErrorToHTTPError(pgx.ErrNoRows)
	}
	return nil
}

// ListPolls returns the owner's polls, newest first, with options and vote
// counts but no votes.
func (r *Repository) ListPolls(
	ctx context.Context,
	ownerID string,
) ([]domain.Poll, error) {
	q := sqlc.New(r.db)
	rows, err := q.ListPolls(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	polls := make([]domain.Poll, 0, len(rows))
	for _, row := range rows {
		p := domain.Poll{
			ID:               row.PID,
			Title:            row.Title,
			ShareToken:       row.ShareToken,
			Options:          nil,
			Votes:            nil,
			VoteCount:        int(row.VoteCount),
			HideParticipants: row.HideParticipants,
			CreatedAt:        row.CreatedAt,
			ClosesAt:         row.ClosesAt,
			ClosedAt:         row.ClosedAt,
		}
		if p.Options, err = r.options(ctx, row.PID); err != nil {
			return nil, err
		}
		polls = append(polls, p)
	}
	return polls, nil
}

// GetPoll returns the owner's poll with options and votes.
func (r *Repository) GetPoll(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
) (domain.Poll, error) {
	q := sqlc.New(r.db)
	row, err := q.GetPoll(ctx, sqlc.GetPollParams{ID: id, OwnerUserID: ownerID})
	if err != nil {
		return domain.Poll{}, postgres.PgxErrorToHTTPError(err)
	}
	return r.loadPoll(ctx, domain.Poll{
		ID:               row.PID,
		Title:            row.Title,
		ShareToken:       row.ShareToken,
		Options:          nil,
		Votes:            nil,
		VoteCount:        0,
		HideParticipants: row.HideParticipants,
		CreatedAt:        row.CreatedAt,
		ClosesAt:         row.ClosesAt,
		ClosedAt:         row.ClosedAt,
	})
}

// GetPollByToken returns the poll behind a share token with options and votes.
func (r *Repository) GetPollByToken(
	ctx context.Context,
	token string,
) (domain.Poll, error) {
	q := sqlc.New(r.db)
	row, err := q.GetPollByToken(ctx, token)
	if err != nil {
		return domain.Poll{}, postgres.PgxErrorToHTTPError(err)
	}
	return r.loadPoll(ctx, domain.Poll{
		ID:               row.PID,
		Title:            row.Title,
		ShareToken:       row.ShareToken,
		Options:          nil,
		Votes:            nil,
		VoteCount:        0,
		HideParticipants: row.HideParticipants,
		CreatedAt:        row.CreatedAt,
		ClosesAt:         row.ClosesAt,
		ClosedAt:         row.ClosedAt,
	})
}

func (r *Repository) loadPoll(
	ctx context.Context,
	p domain.Poll,
) (domain.Poll, error) {
	var err error
	if p.Options, err = r.options(ctx, p.ID); err != nil {
		return domain.Poll{}, err
	}
	if p.Votes, err = r.votes(ctx, p.ID); err != nil {
		return domain.Poll{}, err
	}
	p.VoteCount = len(p.Votes)
	return p, nil
}

func (r *Repository) options(
	ctx context.Context,
	pollID string,
) ([]domain.Option, error) {
	id, err := uuid.Parse(pollID)
	if err != nil {
		return nil, err
	}
	rows, err := sqlc.New(r.db).ListOptions(ctx, id)
	if err != nil {
		return nil, err
	}
	options := make([]domain.Option, 0, len(rows))
	for _, row := range rows {
		options = append(options, domain.Option{ID: row.ID, StartsAt: row.StartsAt})
	}
	return options, nil
}

func (r *Repository) votes(
	ctx context.Context,
	pollID string,
) ([]domain.Vote, error) {
	id, err := uuid.Parse(pollID)
	if err != nil {
		return nil, err
	}
	rows, err := sqlc.New(r.db).ListVotes(ctx, id)
	if err != nil {
		return nil, err
	}
	votes := []domain.Vote{}
	for _, row := range rows {
		if len(votes) == 0 || votes[len(votes)-1].ID != row.VID {
			votes = append(votes, domain.Vote{ID: row.VID, Name: row.Name, Answers: nil})
		}
		if row.OptionID != nil && row.Answer.Valid {
			last := &votes[len(votes)-1]
			last.Answers = append(last.Answers, domain.VoteAnswer{
				OptionID: row.OptionID.String(),
				Answer:   domain.Answer(row.Answer.String),
			})
		}
	}
	return votes, nil
}

// CreateVote stores a vote on the poll unless it already holds maxVotes.
// Answers must cover the poll's own options; the caller checks that.
func (r *Repository) CreateVote(
	ctx context.Context,
	pollID uuid.UUID,
	name, secretHash string,
	answers []domain.VoteAnswer,
	maxVotes int,
) (domain.Vote, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Vote{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlc.New(tx)
	// Locking the poll row serialises concurrent votes, so the cap holds.
	count, err := q.LockPollVoteCount(ctx, pollID)
	if err != nil {
		return domain.Vote{}, postgres.PgxErrorToHTTPError(err)
	}
	if count >= int64(maxVotes) {
		return domain.Vote{}, domain.ErrPollFull
	}

	row, err := q.CreateVote(ctx, sqlc.CreateVoteParams{
		PollID:     pollID,
		Name:       name,
		SecretHash: secretHash,
	})
	if err != nil {
		return domain.Vote{}, postgres.PgxErrorToHTTPError(err)
	}
	v := domain.Vote{ID: row.ID, Name: row.Name, Answers: nil}
	if err = insertAnswers(ctx, q, v.ID, answers); err != nil {
		return domain.Vote{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Vote{}, err
	}
	v.Answers = answers
	return v, nil
}

// UpdateVote replaces a vote's name and answers when secretHash matches the
// stored one; any other outcome is ErrResourceNotFound or domain.ErrWrongSecret.
func (r *Repository) UpdateVote(
	ctx context.Context,
	pollID, voteID uuid.UUID,
	secretHash, name string,
	answers []domain.VoteAnswer,
) (domain.Vote, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return domain.Vote{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlc.New(tx)
	stored, err := q.LockVote(ctx, sqlc.LockVoteParams{ID: voteID, PollID: pollID})
	if err != nil {
		return domain.Vote{}, postgres.PgxErrorToHTTPError(err)
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(secretHash)) != 1 {
		return domain.Vote{}, domain.ErrWrongSecret
	}
	if err = q.UpdateVoteName(ctx, sqlc.UpdateVoteNameParams{
		ID:   voteID,
		Name: name,
	}); err != nil {
		return domain.Vote{}, err
	}
	if err = q.DeleteVoteAnswers(ctx, voteID); err != nil {
		return domain.Vote{}, err
	}
	if err = insertAnswers(ctx, q, voteID.String(), answers); err != nil {
		return domain.Vote{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Vote{}, err
	}
	return domain.Vote{ID: voteID.String(), Name: name, Answers: answers}, nil
}

func insertAnswers(
	ctx context.Context,
	q *sqlc.Queries,
	voteID string,
	answers []domain.VoteAnswer,
) error {
	vote, err := uuid.Parse(voteID)
	if err != nil {
		return err
	}
	for _, a := range answers {
		optionID, parseErr := uuid.Parse(a.OptionID)
		if parseErr != nil {
			return parseErr
		}
		if insertErr := q.InsertVoteAnswer(ctx, sqlc.InsertVoteAnswerParams{
			VoteID:   vote,
			OptionID: optionID,
			Answer:   string(a.Answer),
		}); insertErr != nil {
			return postgres.PgxErrorToHTTPError(insertErr)
		}
	}
	return nil
}
