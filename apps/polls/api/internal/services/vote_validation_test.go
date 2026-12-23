package services_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
	pollsdb "tools.xdoubleu.com/apps/polls/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/polls/api/internal/services"
)

// unreadableID serves a poll whose stored id is not a UUID.
type unreadableID struct{ services.Repository }

func (unreadableID) GetPollByToken(context.Context, string) (domain.Poll, error) {
	//nolint:exhaustruct // only the id is read
	return domain.Poll{ID: "x"}, nil
}

func TestInvalidVotesAreRejected(t *testing.T) {
	ctx := context.Background()
	s := services.NewPollsService(pollsdb.New(testDB))
	poll, err := s.CreatePoll(ctx, uuid.NewString(), "p", false, nil, twoTimes())
	require.NoError(t, err)

	_, err = s.UpdateVote(ctx, poll.ShareToken, uuid.New(), "s", "", nil)
	require.Error(t, err)
	_, err = s.UpdateVote(ctx, poll.ShareToken, uuid.New(), "s", "Al", nil)
	require.Error(t, err)

	broken := services.NewPollsService(unreadableID{Repository: nil})
	_, _, err = broken.CastVote(ctx, "t", "Al", nil)
	assert.Error(t, err)
	_, err = broken.UpdateVote(ctx, "t", uuid.New(), "s", "Al", nil)
	assert.Error(t, err)
}
