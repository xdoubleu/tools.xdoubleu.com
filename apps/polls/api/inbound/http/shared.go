package http

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
)

// SharedPath is the address of a poll someone has the link to.
type SharedPath struct {
	Token string `path:"token"`
}

// Ballot is what a voter fills in.
type Ballot struct {
	Name string `json:"name"`
	// One for every option.
	Answers []VoteAnswer `json:"answers" nullable:"false"`
}

// Shared adds the routes for someone with a poll's link. They never read who is
// signed in: the token alone lets them in.
func (h *Handler) Shared(api huma.API) {
	huma.Get(api, "/polls/shared/{token}", h.shared)
	huma.Post(api, "/polls/shared/{token}/votes", h.vote, created)
	huma.Put(api, "/polls/shared/{token}/votes/{id}", h.changeVote, noContent)
}

func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

func (h *Handler) shared(
	ctx context.Context, in *SharedPath,
) (*answer[SharedPoll], error) {
	poll, err := h.polls.GetSharedPoll(ctx, in.Token)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[SharedPoll]{
		Body: sharedPollFrom(poll, h.polls.IsClosed(poll)),
	}, nil
}

type newVote struct {
	SharedPath

	Body Ballot
}

// CastVote is what a voter needs to change the vote later.
type CastVote struct {
	ID string `json:"id"`
	// Sent only once, and the only way to change the vote.
	Secret string `json:"secret"`
}

func (h *Handler) vote(
	ctx context.Context, in *newVote,
) (*answer[CastVote], error) {
	vote, secret, err := h.polls.CastVote(
		ctx, in.Token, in.Body.Name, answersOf(in.Body),
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return &answer[CastVote]{Body: CastVote{ID: vote.ID, Secret: secret}}, nil
}

type changedVote struct {
	SharedPath

	ID   string `path:"id"`
	Body struct {
		Ballot

		Secret string `json:"secret"`
	}
}

func (h *Handler) changeVote(
	ctx context.Context, in *changedVote,
) (*struct{}, error) {
	_, err := h.polls.UpdateVote(
		ctx, in.Token, idOf(in.ID), in.Body.Secret, in.Body.Name,
		answersOf(in.Body.Ballot),
	)
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

func answersOf(b Ballot) []domain.VoteAnswer {
	out := make([]domain.VoteAnswer, len(b.Answers))
	for i, a := range b.Answers {
		out[i] = domain.VoteAnswer(a)
	}
	return out
}
