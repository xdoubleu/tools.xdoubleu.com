package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/services/webpub"
	shareddomain "tools.xdoubleu.com/internal/domain"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	"tools.xdoubleu.com/internal/kit/database"
)

// webPubRoutes serves the Readium manifest and single zip entries of the
// caller's original EPUB. The reader fetches them with its session cookie.
func (a *Handlers) webPubRoutes(prefix string, mux *http.ServeMux) {
	base := "/" + prefix + "/api/book/{bookId}/webpub/"
	mux.Handle(
		"GET "+base+"manifest.json",
		a.services.Auth.AppAccess(prefix, a.webPubManifestHandler),
	)
	mux.Handle(
		"GET "+base+"positions.json",
		a.services.Auth.AppAccess(prefix, a.webPubPositionsHandler),
	)
	mux.Handle(
		"GET "+base+"res/{path...}",
		a.services.Auth.AppAccess(prefix, a.webPubResourceHandler),
	)
}

func (a *Handlers) webPubRequest(
	w http.ResponseWriter,
	r *http.Request,
) (string, uuid.UUID, bool) {
	user := contexttools.GetValue[shareddomain.User](
		r.Context(), constants.UserContextKey,
	)
	if user == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return "", uuid.Nil, false
	}
	bookID, err := uuid.Parse(r.PathValue("bookId"))
	if err != nil {
		http.Error(w, "invalid book id", http.StatusBadRequest)
		return "", uuid.Nil, false
	}
	return user.ID, bookID, true
}

func webPubError(w http.ResponseWriter, err error) {
	if errors.Is(err, database.ErrResourceNotFound) ||
		errors.Is(err, webpub.ErrWebPubResourceNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func (a *Handlers) webPubManifestHandler(w http.ResponseWriter, r *http.Request) {
	userID, bookID, ok := a.webPubRequest(w, r)
	if !ok {
		return
	}
	m, err := a.services.WebPub.Manifest(r.Context(), userID, bookID)
	if err != nil {
		webPubError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/webpub+json")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_ = json.NewEncoder(w).Encode(m)
}

func (a *Handlers) webPubPositionsHandler(w http.ResponseWriter, r *http.Request) {
	userID, bookID, ok := a.webPubRequest(w, r)
	if !ok {
		return
	}
	p, err := a.services.WebPub.Positions(r.Context(), userID, bookID)
	if err != nil {
		webPubError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.readium.position-list+json")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_ = json.NewEncoder(w).Encode(p)
}

func (a *Handlers) webPubResourceHandler(w http.ResponseWriter, r *http.Request) {
	userID, bookID, ok := a.webPubRequest(w, r)
	if !ok {
		return
	}
	res, err := a.services.WebPub.Resource(
		r.Context(), userID, bookID, r.PathValue("path"),
	)
	if err != nil {
		webPubError(w, err)
		return
	}
	defer func() { _ = res.Body.Close() }()
	w.Header().Set("Content-Type", res.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(res.Size, 10))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = io.Copy(w, res.Body)
}
