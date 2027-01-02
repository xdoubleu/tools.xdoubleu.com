package main

import (
	"io"
	"net/http"
	"net/url"
	"regexp"

	"tools.xdoubleu.com/common/api/clients/pocketidapi"
)

const maxAnswer = 1 << 20

var adminRead = regexp.MustCompile(`^/api/admin/users/[0-9A-Za-z-]+(?:/sessions)?$`)

// Proxy forwards only the Pocket ID admin reads the gateway needs, with a
// bearer token.
type Proxy struct {
	source   *pocketidapi.Source
	upstream *url.URL
	client   *http.Client
}

// NewProxy returns a handler that calls upstream for the allowed admin reads.
func NewProxy(
	source *pocketidapi.Source, upstream *url.URL, client *http.Client,
) *Proxy {
	return &Proxy{source: source, upstream: upstream, client: client}
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawQuery != "" || !adminRead.MatchString(r.URL.Path) {
		http.NotFound(w, r)
		return
	}
	token, err := p.source.Token(r.Context())
	if err != nil {
		http.Error(w, "pocket id unavailable", http.StatusBadGateway)
		return
	}
	res, err := p.call(r, token)
	if err != nil {
		http.Error(w, "pocket id unavailable", http.StatusBadGateway)
		return
	}
	if res.StatusCode == http.StatusUnauthorized {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxAnswer))
		_ = res.Body.Close()
		p.source.Forget(token)
		token, err = p.source.Token(r.Context())
		if err != nil {
			http.Error(w, "pocket id unavailable", http.StatusBadGateway)
			return
		}
		res, err = p.call(r, token)
		if err != nil {
			http.Error(w, "pocket id unavailable", http.StatusBadGateway)
			return
		}
	}
	defer res.Body.Close()
	copyHeaders(w.Header(), res.Header)
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
}

func (p *Proxy) call(r *http.Request, token string) (*http.Response, error) {
	target := *p.upstream
	target.Path = r.URL.Path
	target.RawQuery = ""
	req, err := http.NewRequestWithContext(
		r.Context(), http.MethodGet, target.String(), nil,
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return p.client.Do(req)
}

func copyHeaders(dst, src http.Header) {
	for name, values := range src {
		switch http.CanonicalHeaderKey(name) {
		case "Connection", "Keep-Alive", "Proxy-Authenticate",
			"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding",
			"Upgrade", "Content-Length":
			continue
		}
		for _, value := range values {
			dst.Add(name, value)
		}
	}
}
