package http

import (
	"time"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
)

// Option is one date to vote on.
type Option struct {
	ID       string    `json:"id"`
	StartsAt time.Time `json:"startsAt"`
}

// VoteAnswer is a voter's reply to one option.
type VoteAnswer struct {
	OptionID string        `json:"optionId"`
	Answer   domain.Answer `json:"answer"   enum:"yes,maybe,no"`
}

// Vote never carries its secret.
type Vote struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Answers []VoteAnswer `json:"answers" nullable:"false"`
}

// Tally counts the answers one option received.
type Tally struct {
	OptionID string `json:"optionId"`
	Yes      int    `json:"yes"`
	Maybe    int    `json:"maybe"`
	No       int    `json:"no"`
}

// PollSummary is a poll in the owner's list.
type PollSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	VoteCount int       `json:"voteCount"`
	CreatedAt time.Time `json:"createdAt"`
	Closed    bool      `json:"closed"`
}

// Poll is a poll as its owner sees it.
type Poll struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Unguessable; whoever holds it can read the poll and vote.
	ShareToken       string     `json:"shareToken"`
	Options          []Option   `json:"options"            nullable:"false"`
	Votes            []Vote     `json:"votes"              nullable:"false"`
	HideParticipants bool       `json:"hideParticipants"`
	ClosesAt         *time.Time `json:"closesAt,omitempty"`
	Closed           bool       `json:"closed"`
	// The best options of a closed poll; several mean a tie.
	Winners []string `json:"winners" nullable:"false"`
}

// SharedPoll is a poll as someone with the link sees it.
type SharedPoll struct {
	Title   string   `json:"title"`
	Options []Option `json:"options" nullable:"false"`
	// Empty when participants are hidden.
	Votes            []Vote   `json:"votes"            nullable:"false"`
	HideParticipants bool     `json:"hideParticipants"`
	Tallies          []Tally  `json:"tallies"          nullable:"false"`
	Closed           bool     `json:"closed"`
	Winners          []string `json:"winners"          nullable:"false"`
}

func optionsFrom(in []domain.Option) []Option {
	out := make([]Option, len(in))
	for i, o := range in {
		out[i] = Option{ID: o.ID, StartsAt: o.StartsAt.UTC()}
	}
	return out
}

func votesFrom(in []domain.Vote) []Vote {
	out := make([]Vote, len(in))
	for i, v := range in {
		answers := make([]VoteAnswer, len(v.Answers))
		for j, a := range v.Answers {
			answers[j] = VoteAnswer(a)
		}
		out[i] = Vote{ID: v.ID, Name: v.Name, Answers: answers}
	}
	return out
}

func talliesFrom(in []domain.Tally) []Tally {
	out := make([]Tally, len(in))
	for i, t := range in {
		out[i] = Tally(t)
	}
	return out
}

func winnersOf(p domain.Poll, closed bool) []string {
	if winners := p.Winners(); closed && winners != nil {
		return winners
	}
	return []string{}
}

func pollFrom(p domain.Poll, closed bool) Poll {
	return Poll{
		ID:               p.ID,
		Title:            p.Title,
		ShareToken:       p.ShareToken,
		Options:          optionsFrom(p.Options),
		Votes:            votesFrom(p.Votes),
		HideParticipants: p.HideParticipants,
		ClosesAt:         inUTC(p.ClosesAt),
		Closed:           closed,
		Winners:          winnersOf(p, closed),
	}
}

// sharedPollFrom leaves the votes out when the owner hides participants; the
// tallies carry the counts either way.
func sharedPollFrom(p domain.Poll, closed bool) SharedPoll {
	votes := []Vote{}
	if !p.HideParticipants {
		votes = votesFrom(p.Votes)
	}
	return SharedPoll{
		Title:            p.Title,
		Options:          optionsFrom(p.Options),
		Votes:            votes,
		HideParticipants: p.HideParticipants,
		Tallies:          talliesFrom(p.Tallies()),
		Closed:           closed,
		Winners:          winnersOf(p, closed),
	}
}

func inUTC(at *time.Time) *time.Time {
	if at == nil {
		return nil
	}
	utc := at.UTC()
	return &utc
}
