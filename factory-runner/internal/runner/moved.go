package runner

import (
	"context"

	wk "tools.xdoubleu.com/wardkeep/runner"
)

// The job transport, validation and host checks live in wardkeep/runner; these
// names keep this package's code and tests reading as before.
type (
	ClaimedJob = wk.ClaimedJob
	JobAPI     = wk.JobAPI
	EventLine  = wk.EventLine
	JobEnd     = wk.JobEnd
	PhaseTimes = wk.PhaseTimes
	Job        = wk.Job
	Git        = wk.Git
	Reviewed   = wk.Reviewed
)

const BranchPrefix = wk.BranchPrefix

var (
	ErrRefused   = wk.ErrRefused
	ErrHostCheck = wk.ErrHostCheck
)

// Validate refuses a job outside the runner's allowlist.
func Validate(job Job, allowed []string) error { return wk.Validate(job, allowed) }

// ValidRepo reports whether s is a plain owner/name.
func ValidRepo(s string) bool { return wk.ValidRepo(s) }

// CleanSessions deletes the session state of tasks the server reports as Done
// or gone.
func (r *JobRunner) CleanSessions(ctx context.Context) {
	wk.CleanSessions(ctx, r.API, r.Token, r.DataDir, r.Log)
}

// GitHubURL is the usual remote.
func GitHubURL(owner, name string) string { return wk.GitHubURL(owner, name) }
