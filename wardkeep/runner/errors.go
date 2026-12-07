package runner

import (
	"errors"
	"fmt"
)

// Error is a Connect error answered by the server.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("server: %s: %s", e.Code, e.Message)
}

// Unauthenticated reports a rejected device token: the runner was revoked.
func Unauthenticated(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "unauthenticated"
}

// PushUnavailable reports that the server can't give a push token for good: no
// GitHub App is set up, or it isn't installed on the repo. The work then stays
// on the Mac.
func PushUnavailable(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "failed_precondition"
}
