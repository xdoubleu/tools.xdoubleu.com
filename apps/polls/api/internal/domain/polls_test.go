package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
)

func vote(answers ...domain.Answer) domain.Vote {
	v := domain.Vote{ID: "", Name: "", Answers: nil}
	for i, a := range answers {
		v.Answers = append(v.Answers, domain.VoteAnswer{
			OptionID: string(rune('a' + i)), Answer: a,
		})
	}
	return v
}

func pollOf(votes ...domain.Vote) domain.Poll {
	p := domain.Poll{} //nolint:exhaustruct // only options and votes matter
	for _, id := range []string{"a", "b", "c"} {
		p.Options = append(p.Options, domain.Option{ID: id, StartsAt: time.Time{}})
	}
	p.Votes = votes
	return p
}

func TestWinners(t *testing.T) {
	y, m, n := domain.AnswerYes, domain.AnswerMaybe, domain.AnswerNo

	for name, tc := range map[string]struct {
		poll domain.Poll
		want []string
	}{
		"no votes": {pollOf(), nil},
		"only no":  {pollOf(vote(n, n, n)), nil},
		"most yes": {
			pollOf(vote(y, y, n), vote(n, y, n), vote(m, y, m)), []string{"b"},
		},
		"yes beats maybe": {
			pollOf(vote(y, m, m), vote(n, m, m), vote(n, m, m)), []string{"a"},
		},
		"tie on yes, maybe decides": {
			pollOf(vote(y, y, n), vote(m, n, n)), []string{"a"},
		},
		"full tie":   {pollOf(vote(y, y, n), vote(m, m, n)), []string{"a", "b"}},
		"maybe only": {pollOf(vote(n, m, n)), []string{"b"}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.poll.Winners())
		})
	}
}

func TestIsClosed(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Second), now.Add(time.Second)
	with := func(closesAt, closedAt *time.Time) domain.Poll {
		p := pollOf()
		p.ClosesAt, p.ClosedAt = closesAt, closedAt
		return p
	}

	assert.False(t, with(nil, nil).IsClosed(now))
	assert.False(t, with(&future, nil).IsClosed(now))
	assert.True(t, with(&past, nil).IsClosed(now))
	assert.True(t, with(&now, nil).IsClosed(now))
	assert.True(t, with(&future, &past).IsClosed(now))
}
