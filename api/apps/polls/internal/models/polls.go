// Package models holds the polls domain types.
package models

import (
	"errors"
	"time"
)

var (
	// ErrPollFull means the poll holds as many votes as it may.
	ErrPollFull = errors.New("poll is full")
	// ErrPollClosed means the poll was closed or its deadline passed.
	ErrPollClosed = errors.New("poll is closed")
	// ErrWrongSecret means the vote secret does not match the vote.
	ErrWrongSecret = errors.New("wrong vote secret")
)

// Answer is a voter's reply to one option.
type Answer string

const (
	AnswerYes   Answer = "yes"
	AnswerMaybe Answer = "maybe"
	AnswerNo    Answer = "no"
)

type Option struct {
	ID       string
	StartsAt time.Time
}

type VoteAnswer struct {
	OptionID string
	Answer   Answer
}

// Vote never carries its secret.
type Vote struct {
	ID      string
	Name    string
	Answers []VoteAnswer
}

// Tally counts the answers one option received.
type Tally struct {
	OptionID string
	Yes      int
	Maybe    int
	No       int
}

// Tallies counts the poll's votes per option, in option order.
func (p Poll) Tallies() []Tally {
	out := make([]Tally, len(p.Options))
	idx := make(map[string]int, len(p.Options))
	for i, o := range p.Options {
		out[i].OptionID = o.ID
		idx[o.ID] = i
	}
	for _, v := range p.Votes {
		for _, a := range v.Answers {
			i, ok := idx[a.OptionID]
			if !ok {
				continue
			}
			switch a.Answer {
			case AnswerYes:
				out[i].Yes++
			case AnswerMaybe:
				out[i].Maybe++
			case AnswerNo:
				out[i].No++
			}
		}
	}
	return out
}

type Poll struct {
	ID         string
	Title      string
	ShareToken string
	Options    []Option
	Votes      []Vote
	VoteCount  int
	// HideParticipants keeps voters' names from everyone but the owner.
	HideParticipants bool
	CreatedAt        time.Time
	// ClosesAt is the optional deadline; ClosedAt is when the owner closed it.
	ClosesAt *time.Time
	ClosedAt *time.Time
}

// IsClosed reports whether votes are refused at now.
func (p Poll) IsClosed(now time.Time) bool {
	return p.ClosedAt != nil || (p.ClosesAt != nil && !p.ClosesAt.After(now))
}

// Winners returns the ids of the best options: most yes votes, ties broken by
// yes plus maybe. Options still tied after that are all returned; none when no
// one voted yes or maybe.
func (p Poll) Winners() []string {
	var winners []string
	var bestYes, bestYesMaybe int
	for _, t := range p.Tallies() {
		yesMaybe := t.Yes + t.Maybe
		switch {
		case yesMaybe == 0:
		case len(winners) == 0 || t.Yes > bestYes ||
			(t.Yes == bestYes && yesMaybe > bestYesMaybe):
			bestYes, bestYesMaybe, winners = t.Yes, yesMaybe, []string{t.OptionID}
		case t.Yes == bestYes && yesMaybe == bestYesMaybe:
			winners = append(winners, t.OptionID)
		}
	}
	return winners
}
