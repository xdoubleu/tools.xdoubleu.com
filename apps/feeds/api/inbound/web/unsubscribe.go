package web

import (
	"context"
	"html"
	"log/slog"
	"net/http"

	"tools.xdoubleu.com/platform/api/gate"
)

// unsubscriber opts out the user owning a daily email's token.
type unsubscriber interface {
	Unsubscribe(ctx context.Context, token string) (bool, error)
}

// UnsubscribeHandler serves the daily email's unsubscribe link. The token in
// the link is the credential, so the routes are public. GET only shows a
// confirm form, so mail scanners prefetching links don't unsubscribe anyone.
type UnsubscribeHandler struct {
	email  unsubscriber
	logger *slog.Logger
}

func NewUnsubscribeHandler(
	email unsubscriber,
	logger *slog.Logger,
) *UnsubscribeHandler {
	return &UnsubscribeHandler{email: email, logger: logger}
}

func (h *UnsubscribeHandler) Routes(prefix string, r *gate.Router) {
	link := r.Public("the link holds a secret")
	link.HandleFunc("GET /"+prefix+"/email/unsubscribe", h.confirm)
	link.HandleFunc("POST /"+prefix+"/email/unsubscribe", h.unsubscribe)
}

func writePage(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte("<!doctype html><meta charset=utf-8>" +
		"<meta name=viewport content=\"width=device-width\">" +
		"<title>Feeds daily email</title><body style=\"font-family:sans-serif;" +
		"max-width:28rem;margin:3rem auto;padding:0 1rem\">" + body))
}

func (h *UnsubscribeHandler) confirm(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		writePage(w, http.StatusBadRequest, "<p>This unsubscribe link is invalid.</p>")
		return
	}
	writePage(w, http.StatusOK,
		"<p>Stop the daily feeds email?</p>"+
			"<form method=post><input type=hidden name=token value=\""+
			html.EscapeString(token)+"\"><button>Unsubscribe</button></form>")
}

func (h *UnsubscribeHandler) unsubscribe(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writePage(w, http.StatusBadRequest, "<p>This unsubscribe link is invalid.</p>")
		return
	}
	token := r.PostForm.Get("token")
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	ok, err := h.email.Unsubscribe(r.Context(), token)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "daily email: unsubscribe failed",
			"error", err)
		writePage(w, http.StatusInternalServerError,
			"<p>Something went wrong. Try again later.</p>")
		return
	}
	if !ok {
		writePage(w, http.StatusNotFound, "<p>This unsubscribe link is invalid.</p>")
		return
	}
	writePage(w, http.StatusOK,
		"<p>You're unsubscribed from the daily feeds email. "+
			"You can turn it back on in the feed settings.</p>")
}
