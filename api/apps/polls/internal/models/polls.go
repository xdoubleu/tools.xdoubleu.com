// Package models holds the polls domain types.
package models

import (
	"errors"
	"time"
)

var (
	// ErrPollFull means the poll holds as many votes as it may.
	ErrPollFull = errors.New("poll is full")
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
}
