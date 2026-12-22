package jobloop

import (
	"regexp"
	"strconv"
)

// Pull request and CI states as a pull request's status reports them.
const (
	PullOpen   = "open"
	PullMerged = "merged"
	PullClosed = "closed"
	CIPending  = "pending"
	CISuccess  = "success"
	CIFailure  = "failure"
)

// Commit statuses as GitHub names them.
const (
	StatusPending = "pending"
	StatusSuccess = "success"
	StatusFailure = "failure"
)

var pullURLPattern = regexp.MustCompile(`/pull/([0-9]{1,9})/?$`)

// PullNumber is the number in a pull request's address, if it has one.
func PullNumber(prURL string) (int, bool) {
	m := pullURLPattern.FindStringSubmatch(prURL)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// PullRef names a pull request.
type PullRef struct {
	Owner, Repo string
	Number      int
}

// CheckFailure is one failed CI check and what GitHub says about it.
type CheckFailure struct {
	Name    string
	Excerpt string
}

// PullStatus is where a job's pull request stands.
type PullStatus struct {
	// State is PullOpen, PullMerged or PullClosed.
	State string
	// HeadSHA is the commit the pull request is at.
	HeadSHA string
	// CI is CIPending until a check has failed or RequiredCheck has finished,
	// then CISuccess or CIFailure.
	CI string
	// Failed lists the failed checks of a CIFailure.
	Failed []CheckFailure
	// Conflict is set when the pull request conflicts with its base. While GitHub
	// is still computing that, it stays false.
	Conflict bool
	// NoChecks is set when the head commit has no check runs at all.
	NoChecks bool
}

// CommitStatus is a status on a commit.
type CommitStatus struct {
	Owner, Repo, SHA string
	State            string
	Context          string
	Description      string
	TargetURL        string
}
