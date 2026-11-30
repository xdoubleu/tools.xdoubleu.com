package connect

import (
	"context"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/polls/internal/models"
	"tools.xdoubleu.com/apps/polls/internal/services"
	pollsv1 "tools.xdoubleu.com/gen/polls/v1"
	"tools.xdoubleu.com/gen/polls/v1/pollsv1connect"
)

// PublicHandler serves a poll by share token without auth middleware. It must
// never read the user-context key: the token alone authorizes.
type PublicHandler struct {
	polls *services.PollsService
}

func NewPublicHandler(svc *services.PollsService) *PublicHandler {
	return &PublicHandler{polls: svc}
}

var _ pollsv1connect.PublicPollsServiceHandler = (*PublicHandler)(nil)

func (h *PublicHandler) GetSharedPoll(
	ctx context.Context,
	req *pollsv1.GetSharedPollRequest,
) (*pollsv1.GetSharedPollResponse, error) {
	poll, err := h.polls.GetSharedPoll(ctx, req.Token)
	if err != nil {
		return nil, mapError(err)
	}
	closed := h.polls.IsClosed(poll)
	return &pollsv1.GetSharedPollResponse{Poll: publicPollToProto(poll, closed)}, nil
}

func (h *PublicHandler) CastVote(
	ctx context.Context,
	req *pollsv1.CastVoteRequest,
) (*pollsv1.CastVoteResponse, error) {
	vote, secret, err := h.polls.CastVote(
		ctx, req.Token, req.Name, answersFromProto(req.Answers),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &pollsv1.CastVoteResponse{Vote: voteToProto(vote), VoteSecret: secret}, nil
}

func (h *PublicHandler) UpdateVote(
	ctx context.Context,
	req *pollsv1.UpdateVoteRequest,
) (*pollsv1.UpdateVoteResponse, error) {
	voteID, err := uuid.Parse(req.VoteId)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "invalid vote ID")
	}
	vote, err := h.polls.UpdateVote(
		ctx, req.Token, voteID, req.VoteSecret, req.Name, answersFromProto(req.Answers),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &pollsv1.UpdateVoteResponse{Vote: voteToProto(vote)}, nil
}

func answersFromProto(in []*pollsv1.VoteAnswer) []models.VoteAnswer {
	out := make([]models.VoteAnswer, len(in))
	for i, a := range in {
		out[i] = models.VoteAnswer{OptionID: a.OptionId, Answer: answerFromProto(a.Answer)}
	}
	return out
}

func answerFromProto(a pollsv1.Answer) models.Answer {
	switch a {
	case pollsv1.Answer_ANSWER_YES:
		return models.AnswerYes
	case pollsv1.Answer_ANSWER_MAYBE:
		return models.AnswerMaybe
	case pollsv1.Answer_ANSWER_NO:
		return models.AnswerNo
	case pollsv1.Answer_ANSWER_UNSPECIFIED:
		return ""
	}
	return ""
}

// publicPollToProto leaves the votes out when the owner hides participants;
// the tallies carry the counts either way.
func publicPollToProto(p models.Poll, closed bool) *pollsv1.PublicPoll {
	out := &pollsv1.PublicPoll{
		Title:            p.Title,
		Options:          optionsToProto(p.Options),
		Votes:            nil,
		HideParticipants: p.HideParticipants,
		Tallies:          talliesToProto(p.Tallies()),
		ClosesAt:         formatTime(p.ClosesAt),
		Closed:           closed,
	}
	if closed {
		out.WinnerOptionIds = p.Winners()
	}
	if !p.HideParticipants {
		out.Votes = votesToProto(p.Votes)
	}
	return out
}

func talliesToProto(in []models.Tally) []*pollsv1.OptionTally {
	out := make([]*pollsv1.OptionTally, len(in))
	for i, t := range in {
		//nolint:gosec // capped by MaxVotes
		out[i] = &pollsv1.OptionTally{
			OptionId: t.OptionID, Yes: int32(t.Yes), Maybe: int32(t.Maybe), No: int32(t.No),
		}
	}
	return out
}
