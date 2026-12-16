package models

import "time"

// Triage verdicts on a backlog item.
const (
	VerdictUpNext           = "up_next"
	VerdictKeep             = "keep"
	VerdictConsiderDropping = "consider_dropping"
)

// Scopes a verdict is stored for.
const (
	ScopePersonal = "personal"
	ScopeShared   = "shared"
)

// BacklogVerdict is the triage verdict on one backlog item of Subject.
type BacklogVerdict struct {
	Subject string
	Scope   string
	Domain  string
	App     string
	ItemID  string
	Title   string
	Verdict string
	Reason  string
	// Confidence is the model's 0-100 certainty in the verdict.
	Confidence int
	// ProfileHash identifies the taste input the verdict was scored against.
	ProfileHash string
	// Dismissed is set by Keep: the item never returns as consider_dropping.
	Dismissed bool
	ScoredAt  time.Time
	// RemovedAt is set when the item left its app's backlog.
	RemovedAt *time.Time
}
