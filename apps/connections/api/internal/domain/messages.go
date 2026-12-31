package domain

import "errors"

// What can go wrong with a message.
var (
	ErrMaySend = errors.New("this app may not send this")
	ErrNoMail  = errors.New("this person has no address that mail can go to")
)

// Mail is what apps.json calls sending mail.
const Mail = "mail"

// Person is what Pocket ID knows of someone now. Someone who is disabled or gone
// has no groups and no address.
type Person struct {
	ID string
	// Email is empty as long as it has not been verified.
	Email  string
	Groups []string
}
