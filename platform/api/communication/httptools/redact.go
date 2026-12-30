package httptools

import (
	"regexp"
	"strings"
)

// secretSegment matches what follows these folders in an address: a Kobo's key,
// or the link to a poll or a calendar. Whoever has it gets in.
var secretSegment = regexp.MustCompile(
	`(/(?:kobo|polls/shared|shared|vote|ical)/)[^/?#]+`,
)

// RedactPath masks credentials in an address before it is logged or sent to
// Sentry: secret folders, and the query string.
func RedactPath(uri string) string {
	path, _, _ := strings.Cut(uri, "?")
	return secretSegment.ReplaceAllString(path, "${1}redacted")
}
