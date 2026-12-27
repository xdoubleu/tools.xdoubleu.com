// Package pocketid signs people in with Pocket ID. An account counts only once
// its owner has linked it to their user here; nothing is matched by email.
package pocketid

import (
	"errors"
	"time"
)

// Identity is who Pocket ID says signed in.
type Identity struct {
	// Subject is Pocket ID's fixed ID for the account.
	Subject string
	// Username only tells people which account they linked.
	Username string
	// Groups are the names of the groups the account is in.
	Groups []string
	// SignedInAt is when they last proved to Pocket ID who they are. Coming back
	// from an open Pocket ID session doesn't count.
	SignedInAt time.Time
	// Grant lets this app ask about them again.
	Grant Grant
}

var (
	// ErrNotLinked means nobody linked this account, or this user linked none.
	ErrNotLinked = errors.New("pocketid: not linked")
	// ErrAlreadyLinked means the user or the Pocket ID account has another link.
	ErrAlreadyLinked = errors.New("pocketid: already linked")
)
