package runner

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
	line, ok := FindLine(outcome, "Checks:")
	if !ok {
		return fmt.Errorf("%w: the outcome has no `Checks:` line", ErrChecks)
	}
	var bad []string
	n := 0
	for _, part := range splitGates(line) {
		name, status, found := strings.Cut(part.text, "=")
		name = strings.TrimSpace(name)
		status = strings.ToLower(strings.Join(strings.Fields(status), " "))
		if !found || name == "" {
			return fmt.Errorf("%w: malformed `Checks:` line %q", ErrChecks, line)
		}
		n++
		switch {
		case status == "pass":
		case status != statusFail && strings.Contains(part.note, ciCovered):
		case status == statusFail:
			bad = append(bad, name+" fail")
		default:
			bad = append(bad, name+" not run")
		}
	}
	switch {
	case n == 0:
		return fmt.Errorf("%w: the `Checks:` line lists no gate", ErrChecks)
	case len(bad) > 0:
		return fmt.Errorf("%w: not every check passed (%s)",
			ErrChecks, strings.Join(bad, ", "))
	}
	return nil
}

// finishResult is where scripts/factory_finish.sh records its last Checks: line, in
// the clone's git dir.
const finishResult = "factory-finish-result"

// RecordedChecksFailure is nil when the clone's last recorded `make factory/finish`
// run passed or none was recorded; otherwise it names the gates that failed, so an
// outcome that claims pass after a failed run is not published.
func RecordedChecksFailure(cloneDir string) error {
	path := filepath.Join(cloneDir, ".git", finishResult)
	b, err := os.ReadFile(path) //nolint:gosec // job clone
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
