package service

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"

	"github.com/justinas/alice"

	platformmcp "tools.xdoubleu.com/platform/api/mcp"
	"tools.xdoubleu.com/platform/api/middleware"
)

// KeyHeader carries the app's own key, which only the gateway and the app know.
const KeyHeader = "X-Gateway-Key"

// direct answers the addresses that skip the page server.
type direct struct {
	path string
	// mcp is whether the app serves its MCP tools at StandalonePath.
	mcp bool
	api http.Handler
}

// directly returns what of app skips the page server; nothing for most.
func directly(app App, api http.Handler) direct {
	d := direct{path: "", mcp: false, api: nil}
	if app, ok := app.(Direct); ok {
		d.path, d.api = app.DirectPath(), api
	}
	if _, ok := app.(MCP); ok {
		d.mcp, d.api = true, api
	}
	return d
}

func (d direct) has(path string) bool {
	return d.path != "" && strings.HasPrefix(path, d.path)
}

// front passes requests on to the pages, but only the gateway's.
func front(
	key string, pages *url.URL, straight direct, logger *slog.Logger,
) http.Handler {
	//nolint:exhaustruct // the defaults are fine
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(pages)
			// The page server compares it with where a form came from.
			r.Out.Host = r.In.Host
			// The visitor's address, as the gateway passed it on.
			r.Out.Header["X-Forwarded-For"] = r.In.Header["X-Forwarded-For"]
			r.Out.Header.Del(KeyHeader)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.ErrorContext(r.Context(), "no page", slog.Any("error", err))
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	mux := http.NewServeMux()
	// Docker asks this one, to see whether the container works.
	mux.Handle("GET /healthz", proxy)
	mux.Handle("/", alice.New(middleware.Minimal(logger)...).ThenFunc(func(
		w http.ResponseWriter, r *http.Request,
	) {
		got := []byte(r.Header.Get(KeyHeader))
		if subtle.ConstantTimeCompare(got, []byte(key)) != 1 {
			http.Error(w, "only through the gateway", http.StatusForbidden)
			return
		}
		// The gateway judged the address as written; the page server would go up a
		// folder for "%2e%2e", out of a public one.
		if slices.Contains(strings.Split(r.URL.Path, "/"), "..") {
			http.NotFound(w, r)
			return
		}
		if straight.has(r.URL.Path) {
			r.Header.Del(KeyHeader)
			straight.api.ServeHTTP(w, r)
			return
		}
		if straight.mcp && r.URL.Path == platformmcp.StandalonePath {
			straight.api.ServeHTTP(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	return mux
}
