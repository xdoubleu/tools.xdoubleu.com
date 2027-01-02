package http

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/services/kobodevices"
)

// KoboLogEntry is one request of a Kobo and the answer it got. The log holds
// no secrets.
type KoboLogEntry struct {
	Time         time.Time `json:"time"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	Query        string    `json:"query,omitempty"`
	Status       int       `json:"status"`
	Notes        string    `json:"notes,omitempty"`
	RequestBody  string    `json:"requestBody,omitempty"`
	ResponseBody string    `json:"responseBody,omitempty"`
	// The sync headers that were sent, got back and got from the Kobo store.
	RequestHeaders  map[string]string `json:"requestHeaders,omitempty"`
	ResponseHeaders map[string]string `json:"responseHeaders,omitempty"`
	UpstreamHeaders map[string]string `json:"upstreamHeaders,omitempty"`
}

func koboLogEntryFrom(e kobodevices.LogEntry) KoboLogEntry {
	return KoboLogEntry{
		Time:            e.Time,
		Method:          e.Method,
		Path:            e.Path,
		Query:           e.Query,
		Status:          e.Status,
		Notes:           e.Notes,
		RequestBody:     e.RequestBody,
		ResponseBody:    e.ResponseBody,
		RequestHeaders:  e.RequestHeaders,
		ResponseHeaders: e.ResponseHeaders,
		UpstreamHeaders: e.UpstreamHeaders,
	}
}

// koboLog answers with what was captured, the oldest first.
func (h *Handler) koboLog(
	ctx context.Context, in *Path,
) (*answers[KoboLogEntry], error) {
	return many(ctx, h, koboLogEntryFrom)(
		h.services.Library.KoboDeviceLogs(ctx, visitor(ctx), idOf(in.ID)))
}

// clearLog drops what the visitor's own Kobo logged and keeps logging on.
func (h *Handler) clearLog(ctx context.Context, in *Path) (*struct{}, error) {
	id := idOf(in.ID)
	_, err := h.services.Kobo.GetKoboDevice(ctx, visitor(ctx), id)
	if err == nil {
		h.services.KoboLog.Clear(id.String())
	}
	return h.done(ctx, err)
}

func (h *Handler) startLogging(ctx context.Context, in *Path) (*struct{}, error) {
	return h.setLogging(ctx, in, true)
}

func (h *Handler) stopLogging(ctx context.Context, in *Path) (*struct{}, error) {
	return h.setLogging(ctx, in, false)
}

// setLogging switches the log of the visitor's own Kobo. Off also drops it.
func (h *Handler) setLogging(
	ctx context.Context, in *Path, on bool,
) (*struct{}, error) {
	id := idOf(in.ID)
	_, err := h.services.Kobo.GetKoboDevice(ctx, visitor(ctx), id)
	if err == nil {
		h.services.KoboLog.SetEnabled(id.String(), on)
	}
	return h.done(ctx, err)
}
