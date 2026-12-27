package observability

import (
	"github.com/getsentry/sentry-go"

	"tools.xdoubleu.com/platform/api/communication/httptools"
)

// ScrubSentryEvent removes credentials carried in request paths (the Kobo
// device token) from transaction names, request URLs and span descriptions.
func ScrubSentryEvent(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
	event.Transaction = httptools.RedactPath(event.Transaction)
	if event.Request != nil {
		event.Request.URL = httptools.RedactPath(event.Request.URL)
		event.Request.QueryString = ""
	}
	for _, span := range event.Spans {
		span.Description = httptools.RedactPath(span.Description)
	}
	return event
}
