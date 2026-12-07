package local

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"

	"tools.xdoubleu.com/wardcase/session"
	"tools.xdoubleu.com/wardcase/vm"
)

//go:embed settings.html
var settingsPage []byte

// providerSecrets are the provider keys the settings page sets, by Keychain name.
func providerSecrets() []string { return []string{secretClaude, secretOpenRouter} }

const maxBody = 1 << 16

var (
	errBadServer = errors.New("an MCP server needs a lower-case name and an https URL")
	errEmptyKey  = errors.New("the key is empty")
	errNoServer  = errors.New("no such MCP server")
)

// Settings is the settings page's state: provider keys and MCP sign-ins, kept in
// the Keychain, and the config's MCP servers, kept in the config file.
type Settings struct {
	path    string
	secrets Secrets
	open    func(url string) error

	mu  sync.Mutex
	cfg Config
}

// NewSettings returns the settings over the config at path. open shows an MCP
// sign-in URL in the user's browser.
func NewSettings(
	cfg Config, path string, secrets Secrets, open func(url string) error,
) *Settings {
	return &Settings{path: path, secrets: secrets, open: open, mu: sync.Mutex{}, cfg: cfg}
}

// MCPServers is the servers the config holds now, as the engine reads them.
func (s *Settings) MCPServers() []session.MCPConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return mcpConfigs(s.cfg.MCP)
}

type secretState struct {
	Name string `json:"name"`
	Set  bool   `json:"set"`
}

type mcpState struct {
	MCPServer
	SignedIn bool `json:"signedIn"`
}

type settingsState struct {
	Secrets []secretState `json:"secrets"`
	MCP     []mcpState    `json:"mcp"`
	Sentry  sentryState   `json:"sentry"`
}

type sentryState struct {
	SentryConfig

	TokenSet bool `json:"tokenSet"`
}

// state never carries a secret's value, only whether it is set.
func (s *Settings) state() (settingsState, error) {
	st := settingsState{Secrets: nil, MCP: nil, Sentry: sentryState{
		SentryConfig: SentryConfig{BaseURL: "", Org: "", Projects: nil}, TokenSet: false,
	}}
	_, err := s.secrets.Get(secretSentry)
	if err != nil && !errors.Is(err, ErrNoSecret) {
		return st, err
	}
	st.Sentry = sentryState{SentryConfig: s.Sentry(), TokenSet: err == nil}
	for _, name := range providerSecrets() {
		_, gerr := s.secrets.Get(name)
		if gerr != nil && !errors.Is(gerr, ErrNoSecret) {
			return st, gerr
		}
		st.Secrets = append(st.Secrets, secretState{Name: name, Set: gerr == nil})
	}
	s.mu.Lock()
	servers := slices.Clone(s.cfg.MCP)
	s.mu.Unlock()
	for _, m := range servers {
		in, serr := session.MCPSignedIn(s.secrets, m.Name)
		if serr != nil {
			return st, serr //nolint:wrapcheck // names itself
		}
		st.MCP = append(st.MCP, mcpState{MCPServer: m, SignedIn: in})
	}
	return st, nil
}

func validServer(m MCPServer) bool {
	u, err := url.Parse(m.URL)
	if err != nil || !vm.MCPServerName(m.Name) || u.Host == "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && loopbackHost(u.Hostname()))
}

func (s *Settings) addServer(m MCPServer) error {
	if !validServer(m) {
		return errBadServer
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cfg
	next.MCP = slices.DeleteFunc(slices.Clone(s.cfg.MCP),
		func(o MCPServer) bool { return o.Name == m.Name })
	next.MCP = append(next.MCP, m)
	if err := next.Save(s.path); err != nil {
		return err
	}
	s.cfg = next
	return nil
}

func (s *Settings) removeServer(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cfg
	next.MCP = slices.DeleteFunc(slices.Clone(s.cfg.MCP),
		func(o MCPServer) bool { return o.Name == name })
	if len(next.MCP) == len(s.cfg.MCP) {
		return errNoServer
	}
	if err := next.Save(s.path); err != nil {
		return err
	}
	s.cfg = next
	return session.SignOutMCP(s.secrets, name) //nolint:wrapcheck // names it
}

// register mounts the settings page and its API. Every API call must come from
// the board's own page; the page itself holds no secret.
func (s *Settings) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /settings", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(settingsPage)
	})
	mux.HandleFunc("GET /settings/api", s.api(s.getState))
	mux.HandleFunc("PUT /settings/api/secrets/{name}", s.api(s.putSecret))
	mux.HandleFunc("DELETE /settings/api/secrets/{name}", s.api(s.deleteSecret))
	mux.HandleFunc("PUT /settings/api/sentry", s.api(s.putSentry))
	mux.HandleFunc("POST /settings/api/mcp", s.api(s.postServer))
	mux.HandleFunc("DELETE /settings/api/mcp/{name}", s.api(
		func(_ http.ResponseWriter, r *http.Request) error {
			return s.removeServer(r.PathValue("name"))
		}))
	mux.HandleFunc("POST /settings/api/mcp/{name}/login", s.api(s.login))
	mux.HandleFunc("POST /settings/api/mcp/{name}/logout", s.api(
		func(_ http.ResponseWriter, r *http.Request) error {
			//nolint:wrapcheck // names it
			return session.SignOutMCP(s.secrets, r.PathValue("name"))
		}))
}

type handlerErr func(http.ResponseWriter, *http.Request) error

func (s *Settings) getState(w http.ResponseWriter, _ *http.Request) error {
	st, err := s.state()
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(st)
}

// api runs h for the board's own page only; an error answers 400, as the
// messages are the user's own input's fault or name what to fix.
func (s *Settings) api(h handlerErr) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !actorFrom(r.Context()).Browser {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := h(w, r); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		}
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v)
}

func (s *Settings) putSecret(w http.ResponseWriter, r *http.Request) error {
	name := r.PathValue("name")
	if !slices.Contains(providerSecrets(), name) {
		return fmt.Errorf("%q is not a provider key", name)
	}
	var body struct {
		Value string `json:"value"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		return fmt.Errorf("read the key: %w", err)
	}
	if body.Value == "" {
		return errEmptyKey
	}
	return s.secrets.Set(name, body.Value)
}

func (s *Settings) deleteSecret(_ http.ResponseWriter, r *http.Request) error {
	name := r.PathValue("name")
	if !slices.Contains(providerSecrets(), name) {
		return fmt.Errorf("%q is not a provider key", name)
	}
	return s.secrets.Delete(name)
}

func (s *Settings) postServer(w http.ResponseWriter, r *http.Request) error {
	var m MCPServer
	if err := decodeBody(w, r, &m); err != nil {
		return fmt.Errorf("read the server: %w", err)
	}
	return s.addServer(m)
}

// login runs the sign-in flow in the user's browser and returns when it ends.
func (s *Settings) login(_ http.ResponseWriter, r *http.Request) error {
	name := r.PathValue("name")
	servers := s.MCPServers()
	known := func(m session.MCPConfig) bool { return m.Name == name }
	if !slices.ContainsFunc(servers, known) {
		return errNoServer
	}
	//nolint:wrapcheck // names it
	return session.SignInMCPFor(r.Context(), servers, s.secrets, name, s.open)
}

// Sentry is the connector config the settings hold now.
func (s *Settings) Sentry() SentryConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Sentry
}

// putSentry saves the connector's config and, when given, its token.
func (s *Settings) putSentry(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		SentryConfig

		Token string `json:"token"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		return fmt.Errorf("read Sentry: %w", err)
	}
	if !body.Valid() {
		return errBadSentry
	}
	if body.Token != "" {
		if err := s.secrets.Set(secretSentry, body.Token); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cfg
	next.Sentry = body.SentryConfig
	if err := next.Save(s.path); err != nil {
		return err
	}
	s.cfg = next
	return nil
}
