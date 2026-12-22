package jobloop

import "errors"

// ErrNoSecret means a credential the runner injects has not been stored.
var ErrNoSecret = errors.New("secret not stored")

// On-limit choices.
const (
	OnLimitWait     = "wait"
	OnLimitFallback = "fallback"
	OnLimitRoutines = "routines"
)
