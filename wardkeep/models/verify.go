package models

import "strings"

// VerifyKind is how a job says its work gets verified.
type VerifyKind string

const (
	// VerifyOwner is a manual test by the owner, with steps.
	VerifyOwner VerifyKind = "owner"
	// VerifyReview is the owner reading the pull request.
	VerifyReview VerifyKind = "review"
	// VerifyAuto is proven by automation the board observes.
	VerifyAuto VerifyKind = "auto"
)

// Signals an auto verification waits for.
const (
	SignalJob    = "job"
	SignalDeploy = "deploy"
	// SignalRoutinePrefix leads "routine:<name>".
	SignalRoutinePrefix = "routine:"
)

// Verify is a job's "Verify:" outcome line.
type Verify struct {
	Kind VerifyKind
	// Signal is the auto signal; empty for owner and review.
	Signal string
	// Steps are the owner's test steps.
	Steps string
}

// ParseVerify reads the last "Verify:" line of an outcome. An absent or
// malformed line is a manual check, the safe default.
func ParseVerify(outcome string) Verify {
	out := Verify{Kind: VerifyReview, Signal: "", Steps: ""}
	lines := strings.Split(outcome, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		rest, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "Verify:")
		if !ok {
			continue
		}
		kind, arg, _ := strings.Cut(strings.TrimSpace(rest), ":")
		arg = strings.TrimSpace(arg)
		switch VerifyKind(strings.TrimSpace(kind)) {
		case VerifyOwner:
			out.Kind, out.Steps = VerifyOwner, arg
		case VerifyAuto:
			out.Kind, out.Signal = VerifyAuto, arg
		case VerifyReview:
		}
		return out
	}
	return out
}
