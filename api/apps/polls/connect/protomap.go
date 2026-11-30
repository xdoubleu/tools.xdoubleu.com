package connect

import (
	"time"

	"tools.xdoubleu.com/apps/polls/internal/models"
	pollsv1 "tools.xdoubleu.com/gen/polls/v1"
)

// pollToProto maps a poll; withVotes also sends the votes and share token.
func pollToProto(p models.Poll, withVotes bool) *pollsv1.Poll {
	out := &pollsv1.Poll{
		Id:               p.ID,
		Title:            p.Title,
		ShareToken:       p.ShareToken,
		HideParticipants: p.HideParticipants,
		Options:          optionsToProto(p.Options),
		Votes:            nil,
		//nolint:gosec // capped by MaxVotes
		VoteCount: int32(max(p.VoteCount, len(p.Votes))),
		CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
	}
	if withVotes {
		out.Votes = votesToProto(p.Votes)
	}
	return out
}

func optionsToProto(in []models.Option) []*pollsv1.PollOption {
	out := make([]*pollsv1.PollOption, len(in))
	for i, o := range in {
		out[i] = &pollsv1.PollOption{
			Id: o.ID, StartsAt: o.StartsAt.UTC().Format(time.RFC3339),
		}
	}
	return out
}

func votesToProto(in []models.Vote) []*pollsv1.Vote {
	out := make([]*pollsv1.Vote, len(in))
	for i, v := range in {
		out[i] = voteToProto(v)
	}
	return out
}

func voteToProto(v models.Vote) *pollsv1.Vote {
	answers := make([]*pollsv1.VoteAnswer, len(v.Answers))
	for i, a := range v.Answers {
		answers[i] = &pollsv1.VoteAnswer{
			OptionId: a.OptionID, Answer: answerToProto(a.Answer),
		}
	}
	return &pollsv1.Vote{Id: v.ID, Name: v.Name, Answers: answers}
}

func answerToProto(a models.Answer) pollsv1.Answer {
	switch a {
	case models.AnswerYes:
		return pollsv1.Answer_ANSWER_YES
	case models.AnswerMaybe:
		return pollsv1.Answer_ANSWER_MAYBE
	case models.AnswerNo:
		return pollsv1.Answer_ANSWER_NO
	}
	return pollsv1.Answer_ANSWER_UNSPECIFIED
}
