package httptools_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/platform/api/communication/httptools"
)

func TestRedactPath(t *testing.T) {
	for in, want := range map[string]string{
		"/api/books/kobo/abc/v1/sync?x=1": "/api/books/kobo/redacted/v1/sync",
		"/books/kobo/abc":                 "/books/kobo/redacted",
		"/api/polls/shared/abc":           "/api/polls/shared/redacted",
		"/polls/shared/abc/votes/v1":      "/polls/shared/redacted/votes/v1",
		"https://x.test/polls/vote/abc?a": "https://x.test/polls/vote/redacted",
		"https://x.test/vote/abc?saved":   "https://x.test/vote/redacted",
		"/mealplans/ical/abc.ics":         "/mealplans/ical/redacted",
		"/api/feeds?token=t":              "/api/feeds",
		"/polls/p1/deadline":              "/polls/p1/deadline",
	} {
		assert.Equal(t, want, httptools.RedactPath(in), in)
	}
}
