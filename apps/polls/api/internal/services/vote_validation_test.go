//nolint:exhaustruct // sparse test fakes
package services_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
	"tools.xdoubleu.com/apps/polls/api/internal/services"
	"tools.xdoubleu.com/common/api/kit/database"
)

// unreadableID serves a poll whose stored id is not a UUID.
type unreadableID struct{ services.Repository }

func (unreadableID) GetPollByToken(context.Context, string) (domain.Poll, error) {
	//nolint:exhaustruct // only the id is read
	return domain.Poll{ID: "x"}, nil
}

func answersFor(poll domain.Poll, answer domain.Answer) []domain.VoteAnswer {
	out := make([]domain.VoteAnswer, 0, len(poll.Options))
	for _, o := range poll.Options {
		out = append(out, domain.VoteAnswer{OptionID: o.ID, Answer: answer})
	}
	return out
}

func TestCreatePollRules(t *testing.T) {
	ctx := context.Background()
	f := newPollFixture(t)
	s := f.svc
	now := time.Now()

	past := now.Add(-time.Minute)
	if _, err := s.CreatePoll(ctx, ownerID, "p", false, &past, twoTimes()); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatalf("past deadline: %v", err)
	}
	equal := now
	if _, err := s.CreatePoll(ctx, ownerID, "p", false, &equal, twoTimes()); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatalf("deadline now: %v", err)
	}
	if _, err := s.CreatePoll(ctx, ownerID, " ", false, nil, twoTimes()); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatal("blank title")
	}
	longTitle := make([]rune, 201)
	for i := range longTitle {
		longTitle[i] = 'x'
	}
	_, err := s.CreatePoll(ctx, ownerID, string(longTitle), false, nil, twoTimes())
	require.ErrorIs(t, err, services.ErrInvalid, "long title")
	_, err = s.CreatePoll(ctx, ownerID, "p", false, nil, nil)
	require.ErrorIs(t, err, services.ErrInvalid, "no options")
	many := make([]time.Time, 41)
	for i := range many {
		many[i] = now.Add(time.Duration(i+1) * time.Hour)
	}
	_, err = s.CreatePoll(ctx, ownerID, "p", false, nil, many)
	require.ErrorIs(t, err, services.ErrInvalid, "too many options")
	at := now.Add(time.Hour)
	_, err = s.CreatePoll(ctx, ownerID, "p", false, nil, []time.Time{at, at})
	require.ErrorIs(t, err, services.ErrInvalid, "duplicate option")

	future := now.Add(2 * time.Hour)
	times := twoTimes()
	poll, err := s.CreatePoll(ctx, ownerID, "  Dinner  ", true, &future, times)
	require.NoError(t, err)
	assert.Equal(t, "Dinner", poll.Title)
	assert.True(t, poll.HideParticipants)
	assert.Equal(t, future, *poll.ClosesAt)
	assert.NotEmpty(t, poll.ShareToken)
	assert.Len(t, poll.Options, 2)
	poll2, err := s.CreatePoll(ctx, ownerID, "Other", false, nil, times)
	require.NoError(t, err)
	assert.NotEqual(t, poll.ShareToken, poll2.ShareToken)

	list, err := s.ListPolls(ctx, ownerID)
	require.NoError(t, err)
	assert.Len(t, list, 2)
	other, err := s.ListPolls(ctx, "other")
	require.NoError(t, err)
	assert.Empty(t, other)
}

func TestDeadlineAndClosePoll(t *testing.T) {
	ctx := context.Background()
	f := newPollFixture(t)
	s := f.svc
	poll, err := s.CreatePoll(ctx, ownerID, "p", false, nil, twoTimes())
	require.NoError(t, err)
	id := uuid.MustParse(poll.ID)

	past := time.Now().Add(-time.Minute)
	if _, err = s.SetDeadline(ctx, ownerID, id, &past); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatal("past deadline")
	}
	future := time.Now().Add(time.Hour)
	updated, err := s.SetDeadline(ctx, ownerID, id, &future)
	require.NoError(t, err)
	assert.Equal(t, future, *updated.ClosesAt)
	updated, err = s.SetDeadline(ctx, ownerID, id, nil)
	require.NoError(t, err)
	assert.Nil(t, updated.ClosesAt)

	closed, err := s.ClosePoll(ctx, ownerID, id)
	require.NoError(t, err)
	assert.NotNil(t, closed.ClosedAt)
	_, err = s.SetDeadline(ctx, "other", id, nil)
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = s.ClosePoll(ctx, "other", id)
	require.ErrorIs(t, err, database.ErrResourceNotFound)
	_, err = s.GetPoll(ctx, "other", id)
	require.ErrorIs(t, err, database.ErrResourceNotFound)

	shared, err := s.GetSharedPoll(ctx, poll.ShareToken)
	require.NoError(t, err)
	assert.Equal(t, poll.ID, shared.ID)
	_, err = s.GetSharedPoll(ctx, "unknown")
	require.ErrorIs(t, err, database.ErrResourceNotFound)
}

//nolint:funlen // one flow covers voting rules
func TestCastVoteAndUpdateVote(t *testing.T) {
	ctx := context.Background()
	f := newPollFixture(t)
	s := f.svc
	poll, err := s.CreatePoll(ctx, ownerID, "p", false, nil, twoTimes())
	require.NoError(t, err)
	answers := answersFor(poll, domain.AnswerYes)

	if _, _, err = s.CastVote(ctx, poll.ShareToken, " ", answers); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatal("blank voter")
	}
	if _, _, err = s.CastVote(ctx, "unknown", "Al", answers); !errors.Is(
		err,
		database.ErrResourceNotFound,
	) {
		t.Fatal("unknown token")
	}
	partial := answers[:1]
	if _, _, err = s.CastVote(ctx, poll.ShareToken, "Al", partial); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatal("partial answers")
	}
	bad := answersFor(poll, "later")
	if _, _, err = s.CastVote(ctx, poll.ShareToken, "Al", bad); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatal("bad answer")
	}
	duplicate := append([]domain.VoteAnswer(nil), answers...)
	duplicate[1] = duplicate[0]
	if _, _, err = s.CastVote(ctx, poll.ShareToken, "Al", duplicate); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatal("duplicate option")
	}
	unknown := append([]domain.VoteAnswer(nil), answers...)
	unknown[0] = domain.VoteAnswer{OptionID: "nope", Answer: domain.AnswerYes}
	if _, _, err = s.CastVote(ctx, poll.ShareToken, "Al", unknown); !errors.Is(
		err,
		services.ErrInvalid,
	) {
		t.Fatal("unknown option")
	}

	vote, secret, err := s.CastVote(ctx, poll.ShareToken, " Al ", answers)
	require.NoError(t, err)
	assert.Equal(t, "Al", vote.Name)
	assert.NotEmpty(t, secret)
	assert.Len(t, f.repo.polls[poll.ID].secrets[vote.ID], 64)
	assert.NotEqual(t, secret, f.repo.polls[poll.ID].secrets[vote.ID])
	assert.Len(t, answers, len(vote.Answers))

	_, err = s.UpdateVote(
		ctx,
		poll.ShareToken,
		uuid.MustParse(vote.ID),
		"wrong",
		"Bo",
		answers,
	)
	require.ErrorIs(t, err, domain.ErrWrongSecret)
	_, err = s.UpdateVote(
		ctx,
		poll.ShareToken,
		uuid.MustParse(vote.ID),
		secret,
		"Bo",
		partial,
	)
	require.ErrorIs(t, err, services.ErrInvalid)
	_, err = s.UpdateVote(
		ctx,
		poll.ShareToken,
		uuid.MustParse(vote.ID),
		secret,
		"",
		answers,
	)
	require.ErrorIs(t, err, services.ErrInvalid)
	updated, err := s.UpdateVote(
		ctx, poll.ShareToken, uuid.MustParse(vote.ID), secret, "Bo",
		answersFor(poll, domain.AnswerMaybe),
	)
	require.NoError(t, err)
	assert.Equal(t, "Bo", updated.Name)
	assert.Equal(t, domain.AnswerMaybe, updated.Answers[0].Answer)

	// A closed poll refuses casts and edits.
	now := time.Now().Add(-time.Minute)
	f.repo.polls[poll.ID].poll.ClosesAt = &now
	_, err = s.UpdateVote(
		ctx, poll.ShareToken, uuid.MustParse(vote.ID), secret, "Bo", answers,
	)
	require.ErrorIs(t, err, domain.ErrPollClosed, "closed edit")
	f.repo.polls[poll.ID].poll.ClosedAt = &now
	if _, _, err = s.CastVote(ctx, poll.ShareToken, "Cy", answers); !errors.Is(
		err,
		domain.ErrPollClosed,
	) {
		t.Fatal("closed cast")
	}

	// Stored poll ids that are not UUIDs are rejected.
	broken := services.NewPollsService(unreadableID{Repository: nil})
	_, _, err = broken.CastVote(ctx, "t", "Al", nil)
	assert.Error(t, err)
	_, err = broken.UpdateVote(ctx, "t", uuid.New(), "s", "Al", nil)
	assert.Error(t, err)

	// The repository's vote cap is returned to the caller.
	capped, err := s.CreatePoll(ctx, ownerID, "cap", false, nil, twoTimes())
	require.NoError(t, err)
	answers = answersFor(capped, domain.AnswerNo)
	for i := range services.MaxVotes {
		_, _, err = s.CastVote(ctx, capped.ShareToken, "v", answers)
		require.NoError(t, err, i)
	}
	_, _, err = s.CastVote(ctx, capped.ShareToken, "v", answers)
	require.ErrorIs(t, err, domain.ErrPollFull)
	assert.Len(t, f.repo.polls[capped.ID].poll.Votes, services.MaxVotes)
}
