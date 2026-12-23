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
	pollsdb "tools.xdoubleu.com/apps/polls/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/polls/api/internal/services"
	"tools.xdoubleu.com/internal/kit/testhelper"
)

func twoTimes() []time.Time {
	return []time.Time{time.Now().Add(time.Hour), time.Now().Add(2 * time.Hour)}
}

type pollOp func(context.Context, *services.PollsService, domain.Poll, domain.Vote,
	string) error

// Every database call of every operation fails once, and the operation says so.
func TestDatabaseFailuresAreReturned(t *testing.T) {
	ctx := context.Background()
	sound := services.NewPollsService(pollsdb.New(testDB))
	at := twoTimes()
	answersFor := func(p domain.Poll) []domain.VoteAnswer {
		out := []domain.VoteAnswer{}
		for _, o := range p.Options {
			out = append(out, domain.VoteAnswer{OptionID: o.ID, Answer: domain.AnswerYes})
		}
		return out
	}

	ops := map[string]pollOp{
		"create": func(
			ctx context.Context, s *services.PollsService, _ domain.Poll,
			_ domain.Vote, _ string,
		) error {
			_, err := s.CreatePoll(ctx, uuid.NewString(), "new", false, nil, at)
			return err
		},
		"cast": func(
			ctx context.Context, s *services.PollsService, p domain.Poll,
			_ domain.Vote, _ string,
		) error {
			_, _, err := s.CastVote(ctx, p.ShareToken, "Bo", answersFor(p))
			return err
		},
		"update": func(
			ctx context.Context, s *services.PollsService, p domain.Poll,
			v domain.Vote, secret string,
		) error {
			_, err := s.UpdateVote(
				ctx, p.ShareToken, uuid.MustParse(v.ID), secret, "Cy", answersFor(p),
			)
			return err
		},
	}

	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			for calls := 0; ; calls++ {
				poll, err := sound.CreatePoll(ctx, uuid.NewString(), "p", false, nil, at)
				require.NoError(t, err)
				vote, secret, err := sound.CastVote(
					ctx, poll.ShareToken, "Al", answersFor(poll),
				)
				require.NoError(t, err)

				f := &testhelper.Fuse{
					Left: calls, Err: errors.New("injected"), Blown: false,
				}
				db := testhelper.FailingDB{DB: testDB, Fuse: f}
				err = op(
					ctx, services.NewPollsService(pollsdb.New(db)),
					poll, vote, secret,
				)
				if !f.Blown {
					require.NoError(t, err)
					return
				}
				assert.Error(t, err, "database call %d", calls+1)
			}
		})
	}
}
