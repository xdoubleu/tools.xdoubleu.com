package kobodevices

import (
	"regexp"
	"unicode/utf8"
)

// What gives access is masked before it is kept: the Kobo's own token in our
// addresses, and what the Kobo store hands out. A body cut off halfway a secret is
// masked too.
var (
	secretInAddress = regexp.MustCompile(`(?i)(kobo(?:\\?/|%2f))[A-Za-z0-9_-]+`)
	secretInJSON    = regexp.MustCompile(
		`("(?:\w*(?:Token|Key|Secret|Password)|\w*_(?:token|key|secret))"` +
			`\s*:\s*")(?:[^"\\]|\\.)*\\?`,
	)
	secretInQuery = regexp.MustCompile(
		`(?i)([\w-]*(?:token|key|secret|password)=)[^&\s"\\]+`,
	)
)

const mask = "${1}redacted"

func masked(s string) string {
	s = secretInAddress.ReplaceAllString(s, mask)
	s = secretInJSON.ReplaceAllString(s, mask)
	return secretInQuery.ReplaceAllString(s, mask)
}

// maskedBody is a body as far as it can be read. One that is no text, such as a
// compressed one, is left out, as its secrets can't be found.
func maskedBody(body string) string {
	// The capture can end halfway a character.
	for cut := 0; cut < utf8.UTFMax && cut <= len(body); cut++ {
		if text := body[:len(body)-cut]; utf8.ValidString(text) {
			return masked(text)
		}
	}
	return "(not text, so not shown)"
}

func maskedHeaders(headers map[string]string) map[string]string {
	if headers == nil {
		return nil
	}
	out := make(map[string]string, len(headers))
	for name, value := range headers {
		out[name] = maskedBody(value)
	}
	return out
}

// masked is the entry without what gives access.
func (e LogEntry) masked() LogEntry {
	e.Path = maskedBody(e.Path)
	e.Query = maskedBody(e.Query)
	e.Notes = maskedBody(e.Notes)
	e.RequestBody = maskedBody(e.RequestBody)
	e.ResponseBody = maskedBody(e.ResponseBody)
	e.RequestHeaders = maskedHeaders(e.RequestHeaders)
	e.ResponseHeaders = maskedHeaders(e.ResponseHeaders)
	e.UpstreamHeaders = maskedHeaders(e.UpstreamHeaders)
	return e
}
