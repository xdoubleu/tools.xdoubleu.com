package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pollshttp "tools.xdoubleu.com/apps/polls/api/inbound/http"
)

const (
	otherUserID = "9b2c1a52-0f0e-4d57-8a2e-2f4a6f3c1d10"

	ok      = http.StatusOK
	created = http.StatusCreated
	refused = http.StatusUnprocessableEntity
	unknown = http.StatusNotFound
)

type body map[string]any

// client sends requests to a server with limits of its own, as the owner.
type client struct {
	t   *testing.T
	url string
}

func newClient(t *testing.T) client {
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
	return client{t: t, url: ts.URL}
}

// send returns the status and the raw answer.
func (c client) send(method, path string, in any) (int, string) {
	c.t.Helper()
	var sent io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.url+path, sent)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, string(raw)
}

func (c client) status(method, path string, in any) int {
	c.t.Helper()
	status, _ := c.send(method, path, in)
	return status
}

// want sends a request that has to succeed, and reads its answer.
func want[T any](c client, status int, method, path string, in any) T {
	c.t.Helper()
	got, raw := c.send(method, path, in)
	require.Equal(c.t, status, got, raw)
	var out T
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

func (c client) poll(id string) pollshttp.Poll {
	c.t.Helper()
	return want[pollshttp.Poll](c, ok, http.MethodGet, "/polls/"+id, nil)
}

func (c client) list() []pollshttp.PollSummary {
	c.t.Helper()
	return want[[]pollshttp.PollSummary](c, ok, http.MethodGet, "/polls", nil)
}

func (c client) shared(poll pollshttp.Poll) pollshttp.SharedPoll {
	c.t.Helper()
	return want[pollshttp.SharedPoll](
		c, ok, http.MethodGet, "/polls/shared/"+poll.ShareToken, nil,
	)
}

func (c client) close(poll pollshttp.Poll) pollshttp.Poll {
	c.t.Helper()
	return want[pollshttp.Poll](
		c, ok, http.MethodPut, "/polls/"+poll.ID+"/closed", nil,
	)
}

func gameNight() body {
	return body{
		"title":   "Game night",
		"options": []string{"2027-01-08T19:00:00Z", "2027-01-09T19:00:00Z"},
	}
}

func (c client) create(in body) pollshttp.Poll {
	c.t.Helper()
	return want[pollshttp.Poll](c, created, http.MethodPost, "/polls", in)
}

func votesPath(poll pollshttp.Poll) string {
	return "/polls/shared/" + poll.ShareToken + "/votes"
}

func answers(poll pollshttp.Poll, vals ...string) []body {
	out := make([]body, len(poll.Options))
	for i, o := range poll.Options {
		out[i] = body{"optionId": o.ID, "answer": vals[i]}
	}
	return out
}

func (c client) vote(
	poll pollshttp.Poll, name string, vals ...string,
) pollshttp.CastVote {
	c.t.Helper()
	return want[pollshttp.CastVote](c, created, http.MethodPost, votesPath(poll),
		body{"name": name, "answers": answers(poll, vals...)})
}

func TestCreateListGetPoll(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())

	assert.Equal(t, "Game night", poll.Title)
	assert.Len(t, poll.Options, 2)
	assert.GreaterOrEqual(t, len(poll.ShareToken), 40)
	assert.NotEqual(t, poll.ShareToken, c.create(gameNight()).ShareToken)
	assert.Len(t, c.list(), 2)

	got := c.poll(poll.ID)
	assert.Equal(t, poll.ShareToken, got.ShareToken)
	assert.Empty(t, got.Votes)
}

func TestCreatePollValidation(t *testing.T) {
	c := newClient(t)
	const opt = "2027-01-08T19:00:00Z"
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	tooMany := make([]string, 41)
	for i := range tooMany {
		tooMany[i] = opt
	}

	for name, in := range map[string]body{
		"no title":      {"title": " ", "options": []string{opt}},
		"long title":    {"title": strings.Repeat("x", 201), "options": []string{opt}},
		"no options":    {"title": "t", "options": []string{}},
		"too many":      {"title": "t", "options": tooMany},
		"duplicate":     {"title": "t", "options": []string{opt, opt}},
		"bad time":      {"title": "t", "options": []string{"tomorrow"}},
		"past deadline": {"title": "t", "options": []string{opt}, "closesAt": past},
		"bad deadline":  {"title": "t", "options": []string{opt}, "closesAt": "soon"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, refused, c.status(http.MethodPost, "/polls", in))
		})
	}
}

func TestSomeoneElsesAndUnknownPolls(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())
	_, err := testDB.Exec(context.Background(),
		"UPDATE polls.polls SET owner_user_id = $2 WHERE id = $1", poll.ID, otherUserID)
	require.NoError(t, err)

	assert.Empty(t, c.list())
	for _, id := range []string{poll.ID, uuid.NewString(), "nope"} {
		assert.Equal(t, unknown, c.status(http.MethodGet, "/polls/"+id, nil), id)
		assert.Equal(t, unknown,
			c.status(http.MethodPut, "/polls/"+id+"/closed", nil), id)
		assert.Equal(t, unknown,
			c.status(http.MethodPut, "/polls/"+id+"/deadline", body{}), id)
	}
}

func TestVoteByTokenAndEditWithSecret(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())
	cast := c.vote(poll, "  Sam ", "yes", "maybe")
	assert.NotEmpty(t, cast.Secret)

	shared := c.shared(poll)
	assert.Equal(t, "Game night", shared.Title)
	require.Len(t, shared.Votes, 1)
	assert.Equal(t, "Sam", shared.Votes[0].Name)
	assert.Len(t, shared.Votes[0].Answers, 2)

	edit := func(secret string) int {
		return c.status(http.MethodPut, votesPath(poll)+"/"+cast.ID, body{
			"secret": secret, "name": "Samantha", "answers": answers(poll, "no", "yes"),
		})
	}
	assert.Equal(t, http.StatusForbidden, edit(""))
	assert.Equal(t, http.StatusForbidden, edit("wrong"))
	assert.Equal(t, http.StatusNoContent, edit(cast.Secret))

	votes := c.poll(poll.ID).Votes
	require.Len(t, votes, 1)
	assert.Equal(t, "Samantha", votes[0].Name)
	assert.EqualValues(t, "no", votes[0].Answers[0].Answer)
	assert.Equal(t, 1, c.list()[0].VoteCount)
}

func TestUpdateVoteOfAnotherPollOrUnknown(t *testing.T) {
	c := newClient(t)
	pollA, pollB := c.create(gameNight()), c.create(gameNight())
	cast := c.vote(pollA, "Sam", "yes", "yes")

	// The vote belongs to poll A, so poll B's link cannot reach it.
	for _, id := range []string{cast.ID, uuid.NewString(), "nope"} {
		assert.Equal(t, unknown,
			c.status(http.MethodPut, votesPath(pollB)+"/"+id, body{
				"secret": cast.Secret, "name": "Sam",
				"answers": answers(pollB, "no", "no"),
			}), id)
	}
}

func TestVoteValidation(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())
	vote := func(name string, answers []body) int {
		return c.status(http.MethodPost, votesPath(poll),
			body{"name": name, "answers": answers})
	}
	both := answers(poll, "yes", "yes")

	// The name cap is 50 characters, counted as runes.
	assert.Equal(t, created, vote(strings.Repeat("é", 50), both))
	assert.Equal(t, refused, vote(strings.Repeat("é", 51), both))
	assert.Equal(t, refused, vote("  ", both))
	assert.Equal(t, refused, vote("Sam", both[:1]))
	assert.Equal(t, refused, vote("Sam", answers(poll, "yes", "perhaps")))

	foreign := answers(poll, "yes", "yes")
	foreign[1]["optionId"] = uuid.NewString()
	assert.Equal(t, refused, vote("Sam", foreign))
	foreign[1]["optionId"] = foreign[0]["optionId"]
	assert.Equal(t, refused, vote("Sam", foreign))

	assert.Equal(t, unknown, c.status(http.MethodPost, "/polls/shared/none/votes",
		body{"name": "Sam", "answers": both}))
	assert.Equal(t, unknown, c.status(http.MethodGet, "/polls/shared/none", nil))
}

func TestVoteCap(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())
	_, err := testDB.Exec(context.Background(), `
		INSERT INTO polls.votes (poll_id, name, secret_hash)
		SELECT $1, 'v' || n, 'h' FROM generate_series(1, 200) n`, poll.ID)
	require.NoError(t, err)

	assert.Equal(t, http.StatusConflict, c.status(http.MethodPost, votesPath(poll),
		body{"name": "late", "answers": answers(poll, "yes", "yes")}))
}

func TestSharedPollsAreRateLimited(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())
	path := "/polls/shared/" + poll.ShareToken

	limited := false
	for range 60 {
		status := c.status(http.MethodGet, path, nil)
		if status == http.StatusTooManyRequests {
			limited = true
			break
		}
		require.Equal(t, ok, status)
	}
	assert.True(t, limited, "expected shared polls to rate limit")

	// The limit is per client, shared by reading and voting, and spares the owner.
	assert.Equal(t, http.StatusTooManyRequests,
		c.status(http.MethodPost, votesPath(poll), body{}))
	assert.Len(t, c.list(), 1)
}

func TestHideParticipants(t *testing.T) {
	c := newClient(t)
	in := gameNight()
	in["hideParticipants"] = true
	poll := c.create(in)
	assert.True(t, poll.HideParticipants)
	c.vote(poll, "Alice", "yes", "no")
	c.vote(poll, "Bob", "yes", "maybe")

	_, raw := c.send(http.MethodGet, "/polls/shared/"+poll.ShareToken, nil)
	assert.NotContains(t, raw, "Alice")
	assert.NotContains(t, raw, "Bob")
	shared := c.shared(poll)
	assert.True(t, shared.HideParticipants)
	assert.Empty(t, shared.Votes)
	require.Len(t, shared.Tallies, 2)
	assert.Equal(t, 2, shared.Tallies[0].Yes)
	assert.Equal(t, 1, shared.Tallies[1].No)
	assert.Equal(t, 1, shared.Tallies[1].Maybe)

	votes := c.poll(poll.ID).Votes
	require.Len(t, votes, 2)
	assert.Equal(t, "Alice", votes[0].Name)
}

func TestVisibleParticipantsByDefault(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())
	c.vote(poll, "Alice", "yes", "no")

	shared := c.shared(poll)
	assert.False(t, shared.HideParticipants)
	require.Len(t, shared.Votes, 1)
	assert.Equal(t, "Alice", shared.Votes[0].Name)
}

func TestClosePollByHand(t *testing.T) {
	c := newClient(t)
	poll := c.create(gameNight())
	cast := c.vote(poll, "Sam", "no", "yes")
	assert.False(t, c.shared(poll).Closed)
	assert.Empty(t, c.shared(poll).Winners)

	best := []string{poll.Options[1].ID}
	closed := c.close(poll)
	assert.True(t, closed.Closed)
	assert.Equal(t, best, closed.Winners)
	// Closing twice is harmless.
	c.close(poll)

	assert.True(t, c.shared(poll).Closed)
	assert.Equal(t, best, c.shared(poll).Winners)
	assert.True(t, c.poll(poll.ID).Closed)
	assert.True(t, c.list()[0].Closed)

	both := answers(poll, "yes", "yes")
	assert.Equal(t, http.StatusConflict, c.status(http.MethodPost, votesPath(poll),
		body{"name": "Late", "answers": both}))
	assert.Equal(t, http.StatusConflict,
		c.status(http.MethodPut, votesPath(poll)+"/"+cast.ID,
			body{"secret": cast.Secret, "name": "Sam", "answers": both}))
}

func TestDeadlineClosesPoll(t *testing.T) {
	c := newClient(t)
	future := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	in := gameNight()
	in["closesAt"] = future
	poll := c.create(in)
	require.NotNil(t, poll.ClosesAt)
	assert.True(t, future.Equal(*poll.ClosesAt))
	assert.False(t, poll.Closed)
	c.vote(poll, "Sam", "yes", "yes")

	// The deadline passes: the next vote is refused, with no job in between.
	_, err := testDB.Exec(context.Background(),
		"UPDATE polls.polls SET closes_at = now() - interval '1 second' WHERE id = $1",
		poll.ID)
	require.NoError(t, err)
	assert.Equal(t, http.StatusConflict, c.status(http.MethodPost, votesPath(poll),
		body{"name": "Late", "answers": answers(poll, "yes", "yes")}))
	assert.True(t, c.shared(poll).Closed)
	assert.Len(t, c.shared(poll).Winners, 2)

	// Moving the deadline forward reopens a poll the owner did not close.
	path := "/polls/" + poll.ID + "/deadline"
	moved := want[pollshttp.Poll](c, ok, http.MethodPut, path, body{"closesAt": future})
	assert.False(t, moved.Closed)
	c.vote(poll, "Alex", "yes", "yes")
	assert.Nil(t, want[pollshttp.Poll](c, ok, http.MethodPut, path, body{}).ClosesAt)

	past := time.Now().Add(-time.Hour)
	assert.Equal(t, refused, c.status(http.MethodPut, path, body{"closesAt": past}))
	assert.Equal(t, refused, c.status(http.MethodPut, path, body{"closesAt": "soon"}))
}

func TestWinnerTies(t *testing.T) {
	c := newClient(t)

	// Equal yes, the extra maybe decides.
	byMaybe := c.create(gameNight())
	c.vote(byMaybe, "A", "yes", "yes")
	c.vote(byMaybe, "B", "maybe", "no")
	assert.Equal(t, []string{byMaybe.Options[0].ID}, c.close(byMaybe).Winners)

	// Still level: every tied option wins.
	tied := c.create(gameNight())
	c.vote(tied, "A", "yes", "maybe")
	c.vote(tied, "B", "maybe", "yes")
	assert.Equal(t,
		[]string{tied.Options[0].ID, tied.Options[1].ID}, c.close(tied).Winners)

	// Nobody voted yes or maybe: no winner.
	none := c.create(gameNight())
	c.vote(none, "A", "no", "no")
	assert.Empty(t, c.close(none).Winners)
}
