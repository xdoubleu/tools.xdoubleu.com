package services_test

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
	"tools.xdoubleu.com/apps/polls/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

// fakeRepo is an in-memory polls Repository for service unit tests.
type fakeRepo struct {
	seq     int
	polls   map[string]*fakePoll
	nextOpt int
}

type fakePoll struct {
	poll    domain.Poll
	ownerID string
	secrets map[string]string // vote id -> secret hash
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		seq: 0, polls: map[string]*fakePoll{}, nextOpt: 0,
	}
}

var _ services.Repository = (*fakeRepo)(nil)

func (r *fakeRepo) newID() string {
	r.seq++
	return uuid.MustParse(
		fmt.Sprintf("00000000-0000-4000-8000-%012x", r.seq),
	).String()
}

func copyPoll(p domain.Poll) domain.Poll {
	p.Options = append([]domain.Option(nil), p.Options...)
	p.Votes = make([]domain.Vote, len(p.Votes))
	for i, v := range p.Votes {
		v.Answers = append([]domain.VoteAnswer(nil), v.Answers...)
		p.Votes[i] = v
	}
	return p
}

func (r *fakeRepo) find(id uuid.UUID) (*fakePoll, bool) {
	p, ok := r.polls[id.String()]
	return p, ok
}

func (r *fakeRepo) CreatePoll(
	_ context.Context,
	ownerID, title, token string,
	hideParticipants bool,
	closesAt *time.Time,
	startTimes []time.Time,
) (domain.Poll, error) {
	p := domain.Poll{
		ID: r.newID(), Title: title, ShareToken: token, Options: nil,
		Votes: nil, VoteCount: 0, HideParticipants: hideParticipants,
		CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ClosesAt:  closesAt, ClosedAt: nil,
	}
	for _, at := range startTimes {
		r.nextOpt++
		p.Options = append(p.Options, domain.Option{
			ID: fmt.Sprintf("o%d", r.nextOpt), StartsAt: at,
		})
	}
	r.polls[p.ID] = &fakePoll{
		poll:    copyPoll(p),
		ownerID: ownerID,
		secrets: map[string]string{},
	}
	return p, nil
}

func (r *fakeRepo) SetDeadline(
	_ context.Context, ownerID string, id uuid.UUID, closesAt *time.Time,
) error {
	p, ok := r.find(id)
	if !ok || p.ownerID != ownerID {
		return database.ErrResourceNotFound
	}
	p.poll.ClosesAt = closesAt
	return nil
}

func (r *fakeRepo) ClosePoll(
	_ context.Context, ownerID string, id uuid.UUID,
) error {
	p, ok := r.find(id)
	if !ok || p.ownerID != ownerID {
		return database.ErrResourceNotFound
	}
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	p.poll.ClosedAt = &now
	return nil
}

func (r *fakeRepo) ListPolls(
	_ context.Context, ownerID string,
) ([]domain.Poll, error) {
	out := []domain.Poll{}
	for _, p := range r.polls {
		if p.ownerID == ownerID {
			out = append(out, copyPoll(p.poll))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeRepo) GetPoll(
	_ context.Context, ownerID string, id uuid.UUID,
) (domain.Poll, error) {
	p, ok := r.find(id)
	if !ok || p.ownerID != ownerID {
		return domain.Poll{}, database.ErrResourceNotFound
	}
	return copyPoll(p.poll), nil
}

func (r *fakeRepo) GetPollByToken(
	_ context.Context, token string,
) (domain.Poll, error) {
	for _, p := range r.polls {
		if p.poll.ShareToken == token {
			return copyPoll(p.poll), nil
		}
	}
	return domain.Poll{}, database.ErrResourceNotFound
}

func (r *fakeRepo) CreateVote(
	_ context.Context,
	pollID uuid.UUID,
	name, secretHash string,
	answers []domain.VoteAnswer,
	maxVotes int,
) (domain.Vote, error) {
	p, ok := r.find(pollID)
	if !ok {
		return domain.Vote{}, database.ErrResourceNotFound
	}
	if p.poll.VoteCount+len(p.poll.Votes) >= maxVotes {
		return domain.Vote{}, domain.ErrPollFull
	}
	vote := domain.Vote{
		ID: r.newID(), Name: name,
		Answers: append([]domain.VoteAnswer(nil), answers...),
	}
	p.poll.Votes = append(p.poll.Votes, vote)
	p.secrets[vote.ID] = secretHash
	return vote, nil
}

func (r *fakeRepo) UpdateVote(
	_ context.Context,
	pollID, voteID uuid.UUID,
	secretHash, name string,
	answers []domain.VoteAnswer,
) (domain.Vote, error) {
	p, ok := r.find(pollID)
	if !ok {
		return domain.Vote{}, database.ErrResourceNotFound
	}
	for i, v := range p.poll.Votes {
		if v.ID != voteID.String() {
			continue
		}
		if p.secrets[v.ID] != secretHash {
			return domain.Vote{}, domain.ErrWrongSecret
		}
		v.Name = name
		v.Answers = append([]domain.VoteAnswer(nil), answers...)
		p.poll.Votes[i] = v
		return v, nil
	}
	return domain.Vote{}, database.ErrResourceNotFound
}
