package books

import (
	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/storage"
	"tools.xdoubleu.com/common/api/kit/webfetch"
)

type Clients struct {
	UniCat      services.UniCatClient
	Hardcover   services.HardcoverClient
	ObjectStore storage.ObjectStore
	// Wikidata is the second series source; nil disables its refresh.
	Wikidata services.SeriesLookup
	// WebFetch fetches external web content (articles, RSS bodies, PDFs,
	// images) with size caps and conditional-GET support.
	WebFetch webfetch.Client
	// KoboStoreBaseURL is the upstream Kobo store base URL used for proxy/merge.
	// Override in tests to point at a stub upstream.
	KoboStoreBaseURL string
	// UpdateFeed opens Kobo Gateway release assets from GitHub.
	UpdateFeed domain.UpdateFeed
	// PublicAPIBaseURL is the externally reachable base URL of this API server
	// (e.g. "https://tools.xdoubleu.com/api"). It is prepended to the library
	// path when building Kobo file download URLs so the device can reach the
	// file handler even when a reverse proxy strips a path prefix before
	// forwarding. Leave empty in tests; koboLibraryBase falls back to
	// request-header derivation.
	PublicAPIBaseURL string
}
