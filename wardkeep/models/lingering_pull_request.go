package models

import "github.com/google/uuid"

// Why an armed pull request lingers.
const (
	LingerConflicting = "conflicting"
	LingerCIFailed    = "ci_failed"
)

// LingeringPullRequest is an open same-repo pull request with auto-merge armed,
// as the poller last read it. It lingers when it is stuck: it conflicts with the
// base, or the required check failed at its current head. Pending CI is not
// stuck. The head at which a fix job already failed is kept beside it in storage.
type LingeringPullRequest struct {
	URL       string
	RepoID    uuid.UUID
	Number    int
	Branch    string
	HeadSHA   string
	Lingering bool
	Reason    string
	// Author is the login that opened it; read each poll, never stored.
	Author string
}
