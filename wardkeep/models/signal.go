package models

import (
	"regexp"
	"strings"
	"time"
)

// TaskSignal is a source event a task fixes: a Sentry issue, or a Dependabot,
// code-scanning or secret-scanning alert. It is derived from the task's text, so
// an id mentioned in a comment counts too.
type TaskSignal struct {
	// Source is the event's kind: "sentry", "dependabot", "code_scanning" or
	// "secret_scanning".
	Source string `json:"source"`
	// ExternalID is the source's own id: the Sentry issue id, or
	// "<owner>/<repo>#<number>" for a security alert.
	ExternalID string `json:"external_id"`
	// URL links to the event; empty when only an id was seen.
	URL string `json:"url"`
	// State is "open" until a closer records the close.
	State string `json:"state"`
	// ClosedAt and ClosedReason are set with a close.
	ClosedAt     *time.Time `json:"closed_at"`
	ClosedReason string     `json:"closed_reason"`
}

// SignalOpen is a signal whose source event is not yet closed.
const SignalOpen = "open"

// SourceRef is a source event found in a task's text.
type SourceRef struct {
	Source     string
	ExternalID string
	URL        string
}

var (
	// sentryRef matches a Sentry issue permalink, as sentry-triage files it.
	sentryRef = regexp.MustCompile(
		`(?i)https?://[a-z0-9.-]*sentry\.io/issues/(\d+)/?`)
	// githubAlertRef matches a GitHub security alert link. The type segment maps
	// to the signal source.
	githubAlertRef = regexp.MustCompile(
		`(?i)https?://github\.com/([^/\s]+)/([^/\s]+)/security/` +
			`(dependabot|code-scanning|secret-scanning)/(\d+)/?`)
)

// alertSource maps a GitHub security URL segment to a signal source.
func alertSource(segment string) string {
	switch strings.ToLower(segment) {
	case "dependabot":
		return "dependabot"
	case "code-scanning":
		return "code_scanning"
	case "secret-scanning":
		return "secret_scanning"
	}
	return ""
}

// trimRefURL drops the trailing punctuation Markdown often leaves on a link.
func trimRefURL(url string) string {
	return strings.TrimRight(url, ").,;:]>'\"")
}

// ParseSourceRefs finds the source events named in text, each once. Sentry
// issues and GitHub security alerts are recognised from their links.
func ParseSourceRefs(text string) []SourceRef {
	out := []SourceRef{}
	seen := map[string]bool{}
	add := func(source, externalID, url string) {
		if source == "" || externalID == "" {
			return
		}
		key := source + "\x00" + externalID
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, SourceRef{Source: source, ExternalID: externalID, URL: url})
	}
	for _, m := range sentryRef.FindAllStringSubmatch(text, -1) {
		add("sentry", m[1], trimRefURL(m[0]))
	}
	for _, m := range githubAlertRef.FindAllStringSubmatch(text, -1) {
		add(alertSource(m[3]), m[1]+"/"+m[2]+"#"+m[4], trimRefURL(m[0]))
	}
	return out
}
