package polls_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pollsv1 "tools.xdoubleu.com/gen/polls/v1"
	"tools.xdoubleu.com/gen/polls/v1/pollsv1connect"
)

const otherUserID = "9b2c1a52-0f0e-4d57-8a2e-2f4a6f3c1d10"

type clients struct {
	owner  pollsv1connect.PollsServiceClient
	public pollsv1connect.PublicPollsServiceClient
}

func newClients(t *testing.T) clients {
	t.Helper()
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)
	t.Cleanup(func() {
		_, err := testDB.Exec(
			context.Background(),
			"DELETE FROM polls.polls WHERE owner_user_id IN ($1, $2)",
			userID, otherUserID,
		)
		require.NoError(t, err)
	})
	transport := connect.NewClient(connecthttp.NewTransport(
		http.DefaultClient, ts.URL, connecthttp.WithReadMaxBytes(0),
	))
	return clients{
		owner:  pollsv1connect.NewPollsServiceClient(transport),
		public: pollsv1connect.NewPublicPollsServiceClient(transport),
	}
}

func requireCode(t *testing.T, err error, code connect.Code) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, code, connect.CodeOf(err))
}

func createPoll(t *testing.T, c clients) *pollsv1.Poll {
	t.Helper()
	res, err := c.owner.CreatePoll(context.Background(), &pollsv1.CreatePollRequest{
		Title:          "Game night",
		OptionStartsAt: []string{"2027-01-08T19:00:00Z", "2027-01-09T19:00:00Z"},
	})
	require.NoError(t, err)
	return res.Poll
}

func answers(poll *pollsv1.Poll, vals ...pollsv1.Answer) []*pollsv1.VoteAnswer {
	out := make([]*pollsv1.VoteAnswer, len(poll.Options))
	for i, o := range poll.Options {
		out[i] = &pollsv1.VoteAnswer{OptionId: o.Id, Answer: vals[i]}
	}
	return out
}

func TestCreateListGetPoll(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	poll := createPoll(t, c)

	assert.Equal(t, "Game night", poll.Title)
	assert.Len(t, poll.Options, 2)
	assert.GreaterOrEqual(t, len(poll.ShareToken), 40)

	other := createPoll(t, c)
	assert.NotEqual(t, poll.ShareToken, other.ShareToken)

	list, err := c.owner.ListPolls(ctx, &pollsv1.ListPollsRequest{})
	require.NoError(t, err)
	require.Len(t, list.Polls, 2)
	assert.Empty(t, list.Polls[0].Votes)

	got, err := c.owner.GetPoll(ctx, &pollsv1.GetPollRequest{Id: poll.Id})
	require.NoError(t, err)
	assert.Equal(t, poll.ShareToken, got.Poll.ShareToken)
	assert.Empty(t, got.Poll.Votes)
}

func TestCreatePollValidation(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	opt := "2027-01-08T19:00:00Z"
	tooMany := make([]string, 41)
	for i := range tooMany {
		tooMany[i] = "2027-01-08T19:00:00Z"
	}

	for name, req := range map[string]*pollsv1.CreatePollRequest{
		"no title":   {Title: " ", OptionStartsAt: []string{opt}},
		"long title": {Title: strings.Repeat("x", 201), OptionStartsAt: []string{opt}},
		"no options": {Title: "t"},
		"too many":   {Title: "t", OptionStartsAt: tooMany},
		"duplicate":  {Title: "t", OptionStartsAt: []string{opt, opt}},
		"bad time":   {Title: "t", OptionStartsAt: []string{"tomorrow"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := c.owner.CreatePoll(ctx, req)
			requireCode(t, err, connect.CodeInvalidArgument)
		})
	}
}

func TestGetPollOtherUsersAndBadID(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	var id string
	require.NoError(t, testDB.QueryRow(ctx, `
		INSERT INTO polls.polls (owner_user_id, title, share_token)
		VALUES ($1, 'x', $2) RETURNING id::text`, otherUserID, uuid.NewString(),
	).Scan(&id))

	_, err := c.owner.GetPoll(ctx, &pollsv1.GetPollRequest{Id: id})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.owner.GetPoll(ctx, &pollsv1.GetPollRequest{Id: "nope"})
	requireCode(t, err, connect.CodeInvalidArgument)

	list, err := c.owner.ListPolls(ctx, &pollsv1.ListPollsRequest{})
	require.NoError(t, err)
	assert.Empty(t, list.Polls)
}

func TestVoteByTokenAndEditWithSecret(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	poll := createPoll(t, c)

	cast, err := c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
		Token: poll.ShareToken,
		Name:  "  Sam ",
		Answers: answers(
			poll, pollsv1.Answer_ANSWER_YES, pollsv1.Answer_ANSWER_MAYBE,
		),
	})
	require.NoError(t, err)
	assert.Equal(t, "Sam", cast.Vote.Name)
	assert.NotEmpty(t, cast.VoteSecret)

	shared, err := c.public.GetSharedPoll(ctx, &pollsv1.GetSharedPollRequest{
		Token: poll.ShareToken,
	})
	require.NoError(t, err)
	assert.Equal(t, "Game night", shared.Poll.Title)
	require.Len(t, shared.Poll.Votes, 1)
	assert.Len(t, shared.Poll.Votes[0].Answers, 2)

	edit := func(secret string) error {
		_, editErr := c.public.UpdateVote(ctx, &pollsv1.UpdateVoteRequest{
			Token:      poll.ShareToken,
			VoteId:     cast.Vote.Id,
			VoteSecret: secret,
			Name:       "Samantha",
			Answers: answers(
				poll, pollsv1.Answer_ANSWER_NO, pollsv1.Answer_ANSWER_YES,
			),
		})
		return editErr
	}
	requireCode(t, edit(""), connect.CodePermissionDenied)
	requireCode(t, edit("wrong"), connect.CodePermissionDenied)
	require.NoError(t, edit(cast.VoteSecret))

	owner, err := c.owner.GetPoll(ctx, &pollsv1.GetPollRequest{Id: poll.Id})
	require.NoError(t, err)
	require.Len(t, owner.Poll.Votes, 1)
	assert.Equal(t, int32(1), owner.Poll.VoteCount)
	assert.Equal(t, "Samantha", owner.Poll.Votes[0].Name)
	assert.Equal(t, pollsv1.Answer_ANSWER_NO, owner.Poll.Votes[0].Answers[0].Answer)

	list, err := c.owner.ListPolls(ctx, &pollsv1.ListPollsRequest{})
	require.NoError(t, err)
	assert.Equal(t, int32(1), list.Polls[0].VoteCount)
}

func TestUpdateVoteOfAnotherPollOrUnknown(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	pollA, pollB := createPoll(t, c), createPoll(t, c)
	cast, err := c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
		Token: pollA.ShareToken, Name: "Sam",
		Answers: answers(pollA, pollsv1.Answer_ANSWER_YES, pollsv1.Answer_ANSWER_YES),
	})
	require.NoError(t, err)

	update := func(token, voteID string) error {
		_, updErr := c.public.UpdateVote(ctx, &pollsv1.UpdateVoteRequest{
			Token: token, VoteId: voteID, VoteSecret: cast.VoteSecret, Name: "Sam",
			Answers: answers(pollB, pollsv1.Answer_ANSWER_NO, pollsv1.Answer_ANSWER_NO),
		})
		return updErr
	}
	// The vote belongs to poll A, so poll B's token cannot reach it.
	requireCode(t, update(pollB.ShareToken, cast.Vote.Id), connect.CodeNotFound)
	requireCode(t, update(pollB.ShareToken, uuid.NewString()), connect.CodeNotFound)
	requireCode(t, update(pollB.ShareToken, "nope"), connect.CodeInvalidArgument)
}

func TestVoteValidation(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	poll := createPoll(t, c)
	yes := pollsv1.Answer_ANSWER_YES

	vote := func(name string, a []*pollsv1.VoteAnswer) error {
		_, err := c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
			Token: poll.ShareToken, Name: name, Answers: a,
		})
		return err
	}

	// The name cap is 50 characters, counted as runes.
	require.NoError(t, vote(strings.Repeat("é", 50), answers(poll, yes, yes)))
	requireCode(t, vote(strings.Repeat("é", 51), answers(poll, yes, yes)),
		connect.CodeInvalidArgument)
	requireCode(t, vote("  ", answers(poll, yes, yes)), connect.CodeInvalidArgument)
	requireCode(t, vote("Sam", answers(poll, yes, yes)[:1]), connect.CodeInvalidArgument)
	requireCode(t, vote("Sam", answers(poll, yes, pollsv1.Answer_ANSWER_UNSPECIFIED)),
		connect.CodeInvalidArgument)

	foreign := answers(poll, yes, yes)
	foreign[1].OptionId = uuid.NewString()
	requireCode(t, vote("Sam", foreign), connect.CodeInvalidArgument)

	repeated := answers(poll, yes, yes)
	repeated[1].OptionId = repeated[0].OptionId
	requireCode(t, vote("Sam", repeated), connect.CodeInvalidArgument)

	_, err := c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
		Token: "unknown", Name: "Sam", Answers: answers(poll, yes, yes),
	})
	requireCode(t, err, connect.CodeNotFound)
	_, err = c.public.GetSharedPoll(ctx, &pollsv1.GetSharedPollRequest{Token: "unknown"})
	requireCode(t, err, connect.CodeNotFound)
}

func TestVoteCap(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	poll := createPoll(t, c)
	_, err := testDB.Exec(ctx, `
		INSERT INTO polls.votes (poll_id, name, secret_hash)
		SELECT $1, 'v' || n, 'h' FROM generate_series(1, 200) n`, poll.Id)
	require.NoError(t, err)

	_, err = c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
		Token: poll.ShareToken, Name: "late",
		Answers: answers(poll, pollsv1.Answer_ANSWER_YES, pollsv1.Answer_ANSWER_YES),
	})
	requireCode(t, err, connect.CodeResourceExhausted)
}

func TestPublicEndpointsAreRateLimited(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	poll := createPoll(t, c)

	limited := false
	for range 60 {
		_, err := c.public.GetSharedPoll(ctx, &pollsv1.GetSharedPollRequest{
			Token: poll.ShareToken,
		})
		if connect.CodeOf(err) == connect.CodeResourceExhausted {
			limited = true
			break
		}
		require.NoError(t, err)
	}
	assert.True(t, limited, "expected the public endpoints to rate limit")

	// The limit is per client, shared by every public RPC, and spares the owner.
	_, err := c.public.CastVote(ctx, &pollsv1.CastVoteRequest{Token: poll.ShareToken})
	requireCode(t, err, connect.CodeResourceExhausted)
	_, err = c.owner.ListPolls(ctx, &pollsv1.ListPollsRequest{})
	require.NoError(t, err)
}

func TestHideParticipants(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	res, err := c.owner.CreatePoll(ctx, &pollsv1.CreatePollRequest{
		Title:            "Secret",
		OptionStartsAt:   []string{"2027-01-08T19:00:00Z", "2027-01-09T19:00:00Z"},
		HideParticipants: true,
	})
	require.NoError(t, err)
	poll := res.Poll
	assert.True(t, poll.HideParticipants)

	_, err = c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
		Token: poll.ShareToken, Name: "Alice",
		Answers: answers(poll, pollsv1.Answer_ANSWER_YES, pollsv1.Answer_ANSWER_NO),
	})
	require.NoError(t, err)
	_, err = c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
		Token: poll.ShareToken, Name: "Bob",
		Answers: answers(poll, pollsv1.Answer_ANSWER_YES, pollsv1.Answer_ANSWER_MAYBE),
	})
	require.NoError(t, err)

	shared, err := c.public.GetSharedPoll(ctx, &pollsv1.GetSharedPollRequest{
		Token: poll.ShareToken,
	})
	require.NoError(t, err)
	assert.True(t, shared.Poll.HideParticipants)
	assert.Empty(t, shared.Poll.Votes)
	require.Len(t, shared.Poll.Tallies, 2)
	assert.EqualValues(t, 2, shared.Poll.Tallies[0].Yes)
	assert.EqualValues(t, 1, shared.Poll.Tallies[1].No)
	assert.EqualValues(t, 1, shared.Poll.Tallies[1].Maybe)
	assert.NotContains(t, shared.Poll.String(), "Alice")
	assert.NotContains(t, shared.Poll.String(), "Bob")

	got, err := c.owner.GetPoll(ctx, &pollsv1.GetPollRequest{Id: poll.Id})
	require.NoError(t, err)
	require.Len(t, got.Poll.Votes, 2)
	assert.Equal(t, "Alice", got.Poll.Votes[0].Name)
}

func TestVisibleParticipantsByDefault(t *testing.T) {
	c := newClients(t)
	ctx := context.Background()
	poll := createPoll(t, c)
	_, err := c.public.CastVote(ctx, &pollsv1.CastVoteRequest{
		Token: poll.ShareToken, Name: "Alice",
		Answers: answers(poll, pollsv1.Answer_ANSWER_YES, pollsv1.Answer_ANSWER_NO),
	})
	require.NoError(t, err)
	shared, err := c.public.GetSharedPoll(ctx, &pollsv1.GetSharedPollRequest{
		Token: poll.ShareToken,
	})
	require.NoError(t, err)
	assert.False(t, shared.Poll.HideParticipants)
	require.Len(t, shared.Poll.Votes, 1)
	assert.Equal(t, "Alice", shared.Poll.Votes[0].Name)
}
