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

type Poll struct {
	ID         string
	Title      string
	ShareToken string
	Options    []Option
	Votes      []Vote
	VoteCount  int
	CreatedAt  time.Time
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
	type score struct{ yes, yesMaybe int }
	scores := make(map[string]score, len(p.Options))
	for _, v := range p.Votes {
		for _, a := range v.Answers {
			sc := scores[a.OptionID]
			switch a.Answer {
			case AnswerYes:
				sc.yes++
				sc.yesMaybe++
			case AnswerMaybe:
				sc.yesMaybe++
			case AnswerNo:
			}
			scores[a.OptionID] = sc
		}
	}
	best := score{yes: 0, yesMaybe: 0}
	var winners []string
	for _, o := range p.Options {
		sc := scores[o.ID]
		switch {
		case sc.yesMaybe == 0:
		case len(winners) == 0 || sc.yes > best.yes ||
			(sc.yes == best.yes && sc.yesMaybe > best.yesMaybe):
			best, winners = sc, []string{o.ID}
		case sc == best:
			winners = append(winners, o.ID)
		}
	}
	return winners
}
