package domain

import (
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain/reviewpolicy"
)

type Harness string

const (
	HarnessClaudeCode Harness = "claude_code"
	HarnessOpenCode   Harness = "opencode"
	// HarnessInvalid stands for an unrecognised value; Valid rejects it.
	HarnessInvalid Harness = "invalid"
)

// Valid reports whether h is a known harness.
func (h Harness) Valid() bool {
	return h == HarnessClaudeCode || h == HarnessOpenCode
}

// Repo is a GitHub repository the factory runs jobs for, with the settings
// those jobs need.
type Repo struct {
	ID               uuid.UUID
	Owner            string
	Name             string
	DefaultBranch    string
	TimeLimitMinutes int
	// AutoPickup lets the runner take this repo's Ready tasks without a press of Run.
	AutoPickup bool
	// RequireReview keeps auto-merge off on this repo's agent PRs until a human reviews.
	RequireReview bool
	// SentryProjects are the Sentry project slugs whose issues belong to this
	// repo; empty for none.
	SentryProjects []string
	// RedPRLabel and RedPRBranchPrefix scope which open PRs count as red: those
	// carrying the label or whose head branch starts with the prefix. Either
	// may be empty.
	RedPRLabel        string
	RedPRBranchPrefix string
	// AlertSecretHash is the SHA-256 of the secret that authenticates alerts posted
	// to this repo's webhook; empty until one is generated. Never leaves the store.
	AlertSecretHash string
	// ArchivedAt is when the repo was removed from the board; nil while active. An
	// archived repo keeps its tasks read-only and takes no jobs.
	ArchivedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Archived reports whether the repo was removed from the board.
func (r *Repo) Archived() bool { return r.ArchivedAt != nil }

// SeverityCritical marks an alert or issue that is an outage.
const SeverityCritical = "critical"

// CheckActive is nil for an active repo and a conflict for an archived one.
func (r *Repo) CheckActive() error {
	if r.Archived() {
		return Conflict("this repo was removed from the board")
	}
	return nil
}

// Review is what the repo's policy asks of its pull requests.
func (r Repo) Review() reviewpolicy.Decision {
	return reviewpolicy.For(r.RequireReview, r.Owner)
}
