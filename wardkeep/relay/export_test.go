package relay

import "time"

// SetTimeouts shortens the long-poll hold and the browser's wait.
func SetTimeouts(r *Relay, hold, timeout time.Duration) {
	r.hold, r.timeout = hold, timeout
}
