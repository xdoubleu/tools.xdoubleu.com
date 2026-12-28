package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/platform/api/gate"
)

// coverCtxTimeout bounds the whole cover read path well below the server's write
// timeout; past it the write fails silently and the <img> hangs.
// coverFetchTimeout covers only the external fetch.
const coverCtxTimeout = 8 * time.Second

// coverRoutes mounts the public, CDN-cacheable cover proxy.
func (app *Handlers) coverRoutes(prefix string, r *gate.Router) {
	r.Public("covers are cached by the CDN").HandleFunc(
		"GET /"+prefix+"/api/cover/{bookId}",
		app.coverHandler,
	)
}

// coverHandler handles GET /{prefix}/api/cover/{bookId}: the image on a hit,
// 404 on a miss.
func (app *Handlers) coverHandler(w http.ResponseWriter, r *http.Request) {
	bookID, err := uuid.Parse(r.PathValue("bookId"))
	if err != nil {
		http.Error(w, "invalid book id", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), coverCtxTimeout)
	defer cancel()

	img, err := app.services.Books.ReadBookCover(ctx, bookID)
	if err != nil {
		if errors.Is(err, services.ErrCoverNotFound) {
			http.Error(w, "cover not found", http.StatusNotFound)
			return
		}

		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// The URL carries a hash of the cover's source (?v=), so a changed cover
	// gets a new URL and the bytes can be cached for good.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", img.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(img.Data)))
	_, _ = w.Write(img.Data)
}
