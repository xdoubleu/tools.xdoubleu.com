package jobloop

import "errors"

// PushUnavailable reports that the server can't give a push token for good: no
// GitHub App is set up, or it isn't installed on the repo. The work then stays
// on the Mac.
func PushUnavailable(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "failed_precondition"
}
