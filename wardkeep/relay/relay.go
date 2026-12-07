package relay

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	codeTTL     = 10 * time.Minute
	pollHold    = 20 * time.Second
	onlineAfter = 45 * time.Second
	callTimeout = 25 * time.Second
	queueSize   = 32
	maxBody     = 1 << 20
	respMax     = 8 * maxBody
	codeLen     = 10
	tokenBytes  = 32
	idBytes     = 16
)

// forwarded is the request headers the relay hands the local app; everything
// else, cookies and Authorization included, stays on the server.
func forwarded() []string {
	return []string{
		"Content-Type", "Accept", "Connect-Protocol-Version", "Connect-Timeout-Ms",
	}
}

// returned is the response headers sent back to the browser.
func returned() []string { return []string{"Content-Type", "Cache-Control"} }

type call struct {
	req  Request
	resp chan Response
}

// Relay pairs with one local app and carries the owner's requests to it. Its
// state is in memory: a restart means pairing again.
type Relay struct {
	mu       sync.Mutex
	codes    map[string]time.Time
	token    string
	lastSeen time.Time
	pending  map[string]*call
	queue    chan *call
	now      func() time.Time
	hold     time.Duration
	timeout  time.Duration
	base     string
}

// New is a relay whose board is served in the browser under publicBase, the
// path a visitor sees (for example /api/relay/board).
func New(publicBase string) *Relay {
	return &Relay{
		mu:       sync.Mutex{},
		token:    "",
		lastSeen: time.Time{},
		codes:    map[string]time.Time{},
		pending:  map[string]*call{},
		queue:    make(chan *call, queueSize),
		now:      time.Now,
		hold:     pollHold,
		timeout:  callTimeout,
		base:     strings.TrimSuffix(publicBase, "/"),
	}
}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}

// NewCode issues a single-use pairing code valid for ten minutes.
func (r *Relay) NewCode() string {
	code := random(codeLen)[:codeLen]
	r.mu.Lock()
	defer r.mu.Unlock()
	for h, exp := range r.codes {
		if r.now().After(exp) {
			delete(r.codes, h)
		}
	}
	r.codes[hash(code)] = r.now().Add(codeTTL)
	return code
}

// Status reports whether a local app is paired and online.
func (r *Relay) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Status{
		Paired: r.token != "",
		Online: r.token != "" && r.now().Sub(r.lastSeen) < onlineAfter,
	}
}

// Revoke forgets the paired local app.
func (r *Relay) Revoke() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.token = ""
}

func (r *Relay) pair(w http.ResponseWriter, req *http.Request) {
	var in PairRequest
	if err := json.NewDecoder(io.LimitReader(req.Body, maxBody)).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	h := hash(strings.ToUpper(strings.TrimSpace(in.Code)))
	r.mu.Lock()
	exp, ok := r.codes[h]
	delete(r.codes, h)
	if !ok || r.now().After(exp) {
		r.mu.Unlock()
		http.Error(w, "unknown or expired code", http.StatusForbidden)
		return
	}
	token := TokenPrefix + random(tokenBytes)
	r.token = hash(token)
	r.lastSeen = r.now()
	r.mu.Unlock()
	writeJSON(w, PairResponse{Token: token})
}

// authed reports whether the request carries the paired device token.
func (r *Relay) authed(req *http.Request) bool {
	token, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.token != "" &&
		subtle.ConstantTimeCompare([]byte(hash(token)), []byte(r.token)) == 1
}

func (r *Relay) seen() {
	r.mu.Lock()
	r.lastSeen = r.now()
	r.mu.Unlock()
}

// poll holds the local app's request until a browser request arrives or the hold
// ends (204).
func (r *Relay) poll(w http.ResponseWriter, req *http.Request) {
	if !r.authed(req) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	r.seen()
	timer := time.NewTimer(r.hold)
	defer timer.Stop()
	select {
	case c := <-r.queue:
		r.seen()
		writeJSON(w, c.req)
	case <-timer.C:
		r.seen()
		w.WriteHeader(http.StatusNoContent)
	case <-req.Context().Done():
	}
}

func (r *Relay) respond(w http.ResponseWriter, req *http.Request) {
	if !r.authed(req) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var out Response
	body := io.LimitReader(req.Body, respMax)
	if err := json.NewDecoder(body).Decode(&out); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	c := r.pending[req.PathValue("id")]
	delete(r.pending, req.PathValue("id"))
	r.mu.Unlock()
	if c == nil {
		http.Error(w, "unknown request", http.StatusNotFound)
		return
	}
	c.resp <- out
	w.WriteHeader(http.StatusNoContent)
}

// Board serves the paired local board to a browser. The caller must put the
// owner's login in front of it: the relay forwards Sec-Fetch-Site only for a
// request the owner's browser sent from the board's own page.
func (r *Relay) Board(prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !r.Status().Online {
			http.Error(w, "your local Wardkeep is offline", http.StatusServiceUnavailable)
			return
		}
		body, err := io.ReadAll(io.LimitReader(req.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
		path := strings.TrimPrefix(req.URL.Path, strings.TrimSuffix(prefix, "/"))
		if path == "" {
			path = "/"
		}
		if req.URL.RawQuery != "" {
			path += "?" + req.URL.RawQuery
		}
		c := &call{
			req: Request{
				ID: random(idBytes), Method: req.Method, Path: path,
				Header: pick(req), Body: body,
			},
			resp: make(chan Response, 1),
		}
		r.mu.Lock()
		r.pending[c.req.ID] = c
		r.mu.Unlock()
		select {
		case r.queue <- c:
		default:
			r.drop(c.req.ID)
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		select {
		case out := <-c.resp:
			r.write(w, path, out)
		case <-time.After(r.timeout):
			r.drop(c.req.ID)
			http.Error(w, "your local Wardkeep did not answer", http.StatusGatewayTimeout)
		case <-req.Context().Done():
			r.drop(c.req.ID)
		}
	})
}

func (r *Relay) drop(id string) {
	r.mu.Lock()
	delete(r.pending, id)
	r.mu.Unlock()
}

// pick is the headers sent on. Sec-Fetch-Site same-origin is the human mark the
// local app trusts, so it passes only from the browser and never beside an
// Authorization header (an agent's request).
func pick(req *http.Request) http.Header {
	h := http.Header{}
	for _, k := range forwarded() {
		if v := req.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	site := "cross-site"
	if req.Header.Get("Sec-Fetch-Site") == "same-origin" &&
		req.Header.Get("Authorization") == "" {
		site = "same-origin"
	}
	h.Set("Sec-Fetch-Site", site)
	return h
}

// write sends the local app's answer, pointing the page's absolute links at the
// relay's prefix.
func (r *Relay) write(w http.ResponseWriter, path string, out Response) {
	body := out.Body
	ct := out.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "text/html"):
		body = []byte(strings.NewReplacer(`="/`, `="`+r.base+`/`).Replace(string(body)))
	case strings.HasPrefix(path, "/env.js"):
		body = []byte(strings.Replace(string(body), `API_URL:""`, `API_URL:"`+r.base+`"`, 1))
	}
	for _, k := range returned() {
		if v := out.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(out.Status)
	_, _ = w.Write(body)
}

// Mount registers the relay under prefix on mux. gate wraps the owner's routes
// with the owner's login; the device routes authenticate with the device token.
func (r *Relay) Mount(
	mux *http.ServeMux, prefix string, gate func(http.HandlerFunc) http.HandlerFunc,
) {
	prefix = strings.TrimSuffix(prefix, "/")
	mux.HandleFunc("POST "+prefix+"/pair", r.pair)
	mux.HandleFunc("POST "+prefix+"/poll", r.poll)
	mux.HandleFunc("POST "+prefix+"/respond/{id}", r.respond)
	mux.HandleFunc("POST "+prefix+"/code", gate(r.code))
	mux.HandleFunc("GET "+prefix+"/status", gate(r.status))
	mux.HandleFunc("DELETE "+prefix+"/pairing", gate(r.unpair))
	board := gate(r.Board(prefix + "/board").ServeHTTP)
	mux.HandleFunc(prefix+"/board/", board)
}

func (r *Relay) code(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, CodeResponse{Code: r.NewCode()})
}

func (r *Relay) status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, r.Status())
}

func (r *Relay) unpair(w http.ResponseWriter, _ *http.Request) {
	r.Revoke()
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
