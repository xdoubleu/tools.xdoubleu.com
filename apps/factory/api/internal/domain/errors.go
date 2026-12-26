package domain

import "errors"

// The kinds of failure a caller maps to its own transport's codes.
var (
	ErrInvalid   = errors.New("invalid request")
	ErrForbidden = errors.New("forbidden")
	ErrConflict  = errors.New("conflict")
	// ErrRateLimited means the caller sent too much in a short while.
	ErrRateLimited = errors.New("rate limited")
)

// Error is a failure of one kind with a message fit for the user.
type Error struct {
	Kind error
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func (e *Error) Is(target error) bool { return target == e.Kind }

// Invalid is a request that can't be acted on.
func Invalid(msg string) error { return &Error{Kind: ErrInvalid, Msg: msg} }

// Forbidden is a request the actor may not make.
func Forbidden(msg string) error { return &Error{Kind: ErrForbidden, Msg: msg} }

// Conflict is a request the current state rules out.
func Conflict(msg string) error { return &Error{Kind: ErrConflict, Msg: msg} }
