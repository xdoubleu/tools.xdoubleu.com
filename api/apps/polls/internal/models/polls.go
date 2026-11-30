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

type Poll struct {
	ID         string
	Title      string
	ShareToken string
	Options    []Option
	Votes      []Vote
	VoteCount  int
	CreatedAt  time.Time
}
