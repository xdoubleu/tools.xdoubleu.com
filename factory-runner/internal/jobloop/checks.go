package jobloop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ErrChecks is why a finished job's quality gates don't allow a pull request.
var ErrChecks = errors.New("checks")

// ciCovered is the note that marks a gate the sandbox can't run but CI does, as in
// `build=not run (CI checks it)`.
const ciCovered = "ci checks it"

// statusFail is a failed gate in a Checks: line and in scripts/ci.sh's report.
const statusFail = "fail"

// ChecksFailure is nil when the outcome has a `Checks:` line and every gate on
// it passed or was not run because CI checks it. The line looks like
// `Checks: lint=pass, test=pass, docs=pass`; a gate is pass, fail or "not run",
// and a "not run" followed by "(CI checks it)" is left to CI.
func ChecksFailure(outcome string) error {
	_, err := classifyChecks(outcome)
	return err
}

// sandboxFail reports whether a failed gate's note says the sandbox caused it, as in
// `test=fail (also fails without my change)`.
func sandboxFail(note string) bool {
	for _, s := range []string{"also fail", "without my change", "without the change",
		"pre-existing", "preexisting", "sandbox", "unrelated", "on main"} {
		if strings.Contains(note, s) {
			return true
		}
	}
	return false
}

// classifyChecks returns the gates that keep a pull request from opening as it is.
// Those left in sandbox are not run, or failed with a note that the sandbox, not
// the change, caused it. err is nil when none is left.
func classifyChecks(outcome string) ([]string, error) {
	var sandbox []string
	line, ok := FindLine(outcome, "Checks:")
	if !ok {
		return nil, fmt.Errorf("%w: the outcome has no `Checks:` line", ErrChecks)
	}
	var bad []string
	n := 0
	hard := false
	for _, part := range splitGates(line) {
		name, status, found := strings.Cut(part.text, "=")
		name = strings.TrimSpace(name)
		status = strings.ToLower(strings.Join(strings.Fields(status), " "))
		if !found || name == "" {
			return nil, fmt.Errorf("%w: malformed `Checks:` line %q", ErrChecks, line)
		}
		n++
		switch {
		case status == "pass":
		case status != statusFail && strings.Contains(part.note, ciCovered):
		case status == statusFail:
			bad = append(bad, name+" fail")
			if !sandboxFail(part.note) {
				hard = true
				continue
			}
			sandbox = append(sandbox, name)
		default:
			bad = append(bad, name+" not run")
			sandbox = append(sandbox, name)
		}
	}
	switch {
	case n == 0:
		return nil, fmt.Errorf("%w: the `Checks:` line lists no gate", ErrChecks)
	case len(bad) > 0:
		err := fmt.Errorf("%w: not every check passed (%s)",
			ErrChecks, strings.Join(bad, ", "))
		if hard {
			return nil, err
		}
		return sandbox, err
	}
	return nil, nil
}

// SandboxChecksOnly reports whether every gate that kept the job from publishing
// is sandbox-caused: not run, or failed with a note that it fails without the
// change. A recorded `make factory/finish` failure counts only when the outcome
// owns up to that same gate. A real failure, or a missing or malformed line,
// is false, so such a job still goes back to the agent.
func SandboxChecksOnly(outcome, cloneDir string) bool {
	sandbox, err := classifyChecks(outcome)
	if err != nil && len(sandbox) == 0 {
		return false
	}
	recorded, ok := recordedUnexplained(cloneDir, sandbox)
	if !ok {
		return false
	}
	return err != nil || recorded
}

// finishResult is where scripts/factory_finish.sh records its last Checks: line, in
// the clone's git dir.
const finishResult = "factory-finish-result"

// RecordedChecksFailure is nil when the clone's last recorded `make factory/finish`
// run passed or none was recorded; otherwise it names the gates that failed, so an
// outcome that claims pass after a failed run is not published.
func RecordedChecksFailure(cloneDir string) error {
	path := filepath.Join(cloneDir, ".git", finishResult)
	b, err := os.ReadFile(path)
	if err != nil {
		return nil //nolint:nilerr // no recorded run: trust the outcome
	}
	line, ok := FindLine(string(b), "Checks:")
	if !ok {
		return nil
	}
	if err = ChecksFailure("Checks: " + line); err != nil {
		return fmt.Errorf("%w: the last `make factory/finish` run did not pass, "+
			"fix it and rerun it (%s)", ErrChecks,
			strings.TrimPrefix(err.Error(), ErrChecks.Error()+": "))
	}
	return nil
}

// gate is one entry of a `Checks:` line: its text outside parentheses, and the
// lowercased text of its parenthesized notes.
type gate struct{ text, note string }

// splitGates splits a `Checks:` line at top-level commas and semicolons, so a note
// such as "test=fail (web not run; see above)" stays with its gate.
func splitGates(line string) []gate {
	var (
		gates []gate
		text  strings.Builder
		note  strings.Builder
		depth int
	)
	flush := func() {
		if strings.TrimSpace(text.String()) != "" || note.Len() > 0 {
			gates = append(gates, gate{
				text: strings.TrimSpace(text.String()),
				note: strings.ToLower(strings.Join(strings.Fields(note.String()), " ")),
			})
		}
		text.Reset()
		note.Reset()
	}
	for _, r := range line {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
			note.WriteRune(' ')
		case depth > 0:
			note.WriteRune(r)
		case r == ',' || r == ';':
			flush()
		default:
			text.WriteRune(r)
		}
	}
	flush()
	return gates
}

// FindLine returns the text after the last line starting with prefix.
func FindLine(text, prefix string) (string, bool) {
	var (
		found string
		ok    bool
	)
	for l := range strings.SplitSeq(text, "\n") {
		if rest, has := strings.CutPrefix(strings.TrimSpace(l), prefix); has {
			found, ok = strings.TrimSpace(rest), true
		}
	}
	return found, ok
}

// BlockedLine returns the outcome's Blocked: text, false when there is none or it
// says "none" (any case, trailing punctuation allowed).
func BlockedLine(text string) (string, bool) {
	b, ok := FindLine(text, "Blocked:")
	if !ok || strings.EqualFold(strings.TrimRight(b, " .!"), "none") {
		return "", false
	}
	return b, true
}

var taskRefPattern = regexp.MustCompile(`\bT-\d{1,18}\b`)

// WaitingOn returns the tasks named on the outcome's last Waiting-on: or
// Blocked-by: line, in order and without repeats; nil when it has neither.
func WaitingOn(text string) []string {
	line, ok := FindLine(text, "Waiting-on:")
	if by, has := FindLine(text, "Blocked-by:"); has && !ok {
		line, ok = by, true
	}
	if !ok {
		return nil
	}
	var out []string
	for _, ref := range taskRefPattern.FindAllString(line, -1) {
		if !slices.Contains(out, ref) {
			out = append(out, ref)
		}
	}
	return out
}

// recordedUnexplained reports whether the recorded run had a gate beyond the pass or
// CI-covered ones, and whether the outcome's sandbox gates all explain them.
func recordedUnexplained(cloneDir string, sandbox []string) (bool, bool) {
	bad := false
	b, err := os.ReadFile(filepath.Join(cloneDir, ".git", finishResult))
	if err != nil {
		return false, true
	}
	line, ok := FindLine(string(b), "Checks:")
	if !ok {
		return false, true
	}
	for _, part := range splitGates(line) {
		name, status, _ := strings.Cut(part.text, "=")
		name = strings.TrimSpace(name)
		status = strings.ToLower(strings.TrimSpace(status))
		if status == "pass" || strings.Contains(part.note, ciCovered) {
			continue
		}
		if !slices.Contains(sandbox, name) {
			return false, false
		}
		bad = true
	}
	return bad, true
}
