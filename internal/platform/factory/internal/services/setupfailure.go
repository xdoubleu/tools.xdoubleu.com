package services

import (
	"context"
	"regexp"
	"strconv"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

// SetupFailure is a job that could not run its gates because its sandbox was
// not set up: missing dependencies, an unreachable registry, a missing tool.
// A failure in the change itself is never one.
type SetupFailure struct {
	// Cause is a stable slug, so a recurring problem groups as one issue.
	Cause string
	// Repo is the job's repo as owner/name.
	Repo   string
	Task   string
	JobID  string
	Detail string
}

// SetupReporter receives each SetupFailure; nil reports nothing.
type SetupReporter func(ctx context.Context, f SetupFailure)

// SetSetupReporter sets where sandbox setup failures are reported.
func (s *JobService) SetSetupReporter(r SetupReporter) { s.setup = r }

// setupCauses maps wording of a Blocked line to a cause, first match wins. A
// line matching none is no known setup failure and is not reported.
var setupCauses = []struct { //nolint:gochecknoglobals // a constant table
	cause   string
	pattern *regexp.Regexp
}{
	{"empty-node-modules", regexp.MustCompile(
		`(?i)node_modules\b.*\b(empty|missing|absent|not (present|installed|found))|` +
			`(empty|missing|no)\b.*\bnode_modules|npm ci (left|failed)`)},
	{"registry-unreachable", regexp.MustCompile(
		`(?i)registry\b.*\b(unreachable|not reachable|blocked|refused|timed? ?out|failed)|` +
			`\b(unreachable|cannot reach|can't reach|no network)\b.*\b(registry|npm|proxy)|` +
			`ENOTFOUND|EAI_AGAIN|ECONNREFUSED|network (is )?(unreachable|blocked)`)},
	{"nix-store", regexp.MustCompile(`(?i)nix store is unreadable|cannot lock /nix`)},
	{"toolchain-missing", regexp.MustCompile(
		`(?i)\b(nix|go|node|npm|make|docker)\b.*\b(missing|not installed|not found|absent)|` +
			`command not found|(missing|lacks) .*\b(tool|toolchain)\b`)},
	{"job-vm", regexp.MustCompile(
		`(?i)job VM is gone|cannot reach its image or mounts`)},
}

// setupCause names the setup failure a Blocked line describes, "" for none.
func setupCause(blocked string) string {
	for _, c := range setupCauses {
		if c.pattern.MatchString(blocked) {
			return c.cause
		}
	}
	return ""
}

// reportSetup passes a Blocked line that names a setup failure to the reporter.
func (s *JobService) reportSetup(ctx context.Context, job *domain.Job, blocked string) {
	cause := setupCause(blocked)
	if s.setup == nil || cause == "" {
		return
	}
	repo, err := s.repos.Get(ctx, job.RepoID)
	if err != nil {
		return
	}
	task := job.Routine
	if !job.IsRoutine() {
		task = "T-" + strconv.FormatInt(job.TaskNumber, 10)
	}
	s.setup(ctx, SetupFailure{
		Cause: cause, Repo: repo.Owner + "/" + repo.Name, Task: task,
		JobID: job.ID.String(), Detail: blocked,
	})
}
