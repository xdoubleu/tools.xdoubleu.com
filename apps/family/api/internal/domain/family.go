// Package domain holds the types of Family.
package domain

import (
	"errors"

	"github.com/google/uuid"
)

var (
	ErrEmail          = errors.New("not an email address of someone else")
	ErrTooManyInvites = errors.New("too many open invites")
)

// Family is who shares with whom. Members are Pocket ID user IDs.
type Family struct {
	ID      uuid.UUID
	Members []string
}

// Invite waits under an email address until someone who has it answers.
type Invite struct {
	ID         uuid.UUID
	FromUserID string
	Email      string
}
