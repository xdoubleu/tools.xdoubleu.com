package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Secret names of the Grafana connector, in the app's Keychain namespace.
const (
	itemGrafanaURL   = "grafana-url"
	itemGrafanaToken = "grafana-token"

	grafanaName    = "Grafana"
	grafanaTimeout = 15 * time.Second
	grafanaHops    = 3
	keepAlive      = 30 * time.Second
	// maxGrafanaBody caps what one rules response may weigh.
	maxGrafanaBody = 8 << 20
	rulesPath      = "/api/prometheus/grafana/api/v1/rules"
)

var (
	errBadGrafanaURL = errors.New("the Grafana URL must be an http(s) URL")
	errGrafanaOff    = errors.New("Grafana is not configured")
	// errBlockedAddress is a dial to a non-public IP, refused.
	errBlockedAddress = errors.New("connection to non-public address blocked")
)

// inBlockedRange reports whether ip is in a non-public range netip's predicates
// don't cover.
func inBlockedRange(ip netip.Addr) bool {
	for _, prefix := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "2002::/16",
	} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return true
		}
	}
	return false
}

func publicAddr(addr string) bool {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() && !inBlockedRange(ip)
}

// safeClient refuses every dial to a non-public IP, redirects and DNS rebinding
// included: the Grafana URL is user-supplied. wardkeep never imports the api's
// kit, so this mirrors its safedial.
func safeClient() *http.Client {
	dialer := &net.Dialer{ //nolint:exhaustruct //defaults are fine
		Timeout: grafanaTimeout, KeepAlive: keepAlive,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil || !publicAddr(host) {
				return fmt.Errorf("%w: %s", errBlockedAddress, address)
			}
			return nil
		},
	}
	transport := &http.Transport{
		// A proxy would dial the target itself, bypassing the check.
		Proxy:       nil,
		DialContext: dialer.DialContext,
	}
	return &http.Client{
		Timeout:   grafanaTimeout,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= grafanaHops {
				return fmt.Errorf("stopped after %d redirects", grafanaHops)
			}
			return nil
		},
	}
}

// Grafana is the user's own Grafana as a MonitoringSource: its firing and pending
// Grafana-managed alerts. The URL and a service-account token with alert read
// access live in the Keychain.
type Grafana struct {
	secrets Secrets
	client  *http.Client
	now     func() time.Time
}

// NewGrafana returns the connector. client nil dials public addresses only.
func NewGrafana(secrets Secrets, client *http.Client) *Grafana {
	if client == nil {
		client = safeClient()
	}
	return &Grafana{secrets: secrets, client: client, now: time.Now}
}

// Name implements MonitoringSource.
func (*Grafana) Name() string { return grafanaName }

func (g *Grafana) creds() (string, string, error) {
	base, urlErr := g.secrets.Get(itemGrafanaURL)
	token, tokenErr := g.secrets.Get(itemGrafanaToken)
	if errors.Is(urlErr, ErrNoSecret) || errors.Is(tokenErr, ErrNoSecret) {
		return "", "", errGrafanaOff
	}
	if err := errors.Join(urlErr, tokenErr); err != nil {
		return "", "", err
	}
	return base, token, nil
}

// Enabled is whether a URL and token are set; the page leaves an unset connector out.
func (g *Grafana) Enabled() bool {
	_, _, err := g.creds()
	return !errors.Is(err, errGrafanaOff)
}

// GrafanaStatus is what Settings shows; the token is never read back.
type GrafanaStatus struct {
	Configured bool   `json:"configured"`
	URL        string `json:"url,omitempty"`
}

// Status is what Settings shows.
func (g *Grafana) Status() GrafanaStatus {
	base, _, err := g.creds()
	return GrafanaStatus{Configured: err == nil, URL: base}
}

// Save keeps the URL and token in the Keychain.
func (g *Grafana) Save(rawURL, token string) error {
	base, err := cleanGrafanaURL(rawURL)
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) == "" {
		return errEmptyKey
	}
	if err = g.secrets.Set(itemGrafanaURL, base); err != nil {
		return err
	}
	return g.secrets.Set(itemGrafanaToken, strings.TrimSpace(token))
}

// Remove forgets the connector.
func (g *Grafana) Remove() error {
	return errors.Join(
		g.secrets.Delete(itemGrafanaURL), g.secrets.Delete(itemGrafanaToken))
}

func cleanGrafanaURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errBadGrafanaURL
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return strings.TrimRight(u.String(), "/"), nil
}

type grafanaRules struct {
	Data struct {
		Groups []struct {
			Rules []struct {
				Name   string `json:"name"`
				Alerts []struct {
					Labels   map[string]string `json:"labels"`
					State    string            `json:"state"`
					ActiveAt time.Time         `json:"activeAt"`
				} `json:"alerts"`
			} `json:"rules"`
		} `json:"groups"`
	} `json:"data"`
}

// Issues implements MonitoringSource: a firing alert is critical, a pending one a
// warning.
func (g *Grafana) Issues(ctx context.Context) ([]Issue, error) {
	base, token, err := g.creds()
	if err != nil {
		return nil, err
	}
	//nolint:gosec // user-supplied URL, dialed through safeClient
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+rulesPath, nil)
	if err != nil {
		return nil, errBadGrafanaURL
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	res, err := g.client.Do(req) //nolint:gosec // see above
	if err != nil {
		return nil, fmt.Errorf("reach Grafana at %s: %w", base, errors.Unwrap(err))
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized,
		res.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("%s rejected the token (HTTP %d): "+
			"enter a service-account token with alert read access in Settings",
			grafanaName, res.StatusCode)
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s answered HTTP %d", grafanaName, res.StatusCode)
	}
	var rules grafanaRules
	body := io.LimitReader(res.Body, maxGrafanaBody)
	if err = json.NewDecoder(body).Decode(&rules); err != nil {
		return nil, fmt.Errorf("the answer is not Grafana's rules list: %w", err)
	}
	link := base + "/alerting/list"
	var out []Issue
	for _, grp := range rules.Data.Groups {
		for _, rule := range grp.Rules {
			for _, a := range rule.Alerts {
				sev, ok := grafanaSeverity(a.State)
				if !ok {
					continue
				}
				since := a.ActiveAt
				if since.IsZero() {
					since = g.now()
				}
				out = append(out, Issue{
					Source: grafanaName, Title: grafanaTitle(rule.Name, a.Labels),
					Severity: sev, Link: link, Since: since,
				})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Issue) int { return b.Since.Compare(a.Since) })
	return out, nil
}

func grafanaSeverity(state string) (string, bool) {
	switch strings.ToLower(state) {
	case "alerting", "firing":
		return SeverityError, true
	case "pending":
		return SeverityWarning, true
	}
	return "", false
}

// grafanaTitle is the rule's name with its alert's own labels, which tell
// instances of one rule apart.
func grafanaTitle(rule string, labels map[string]string) string {
	var parts []string
	for k, v := range labels {
		if k != "alertname" && k != "grafana_folder" && !strings.HasPrefix(k, "__") {
			parts = append(parts, k+"="+v)
		}
	}
	slices.Sort(parts)
	if len(parts) == 0 {
		return rule
	}
	return rule + " (" + strings.Join(parts, ", ") + ")"
}

type grafanaInput struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func errorBody(err error) map[string]string {
	return map[string]string{"error": err.Error()}
}

func (g *Grafana) put(w http.ResponseWriter, r *http.Request) error {
	var in grafanaInput
	if err := decodeBody(w, r, &in); err != nil {
		return fmt.Errorf("read the connector: %w", err)
	}
	return g.Save(in.URL, in.Token)
}

func (g *Grafana) remove(http.ResponseWriter, *http.Request) error {
	return g.Remove()
}

// WithGrafana serves the connector's Settings API (GET, PUT and DELETE
// /local/grafana) ahead of next, behind the loopback Host check. Only the board's
// own page may change it: the token it takes reads the user's alerts.
func WithGrafana(g *Grafana, logger *slog.Logger, next http.Handler) http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	guard := func(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !actorFrom(r.Context()).Browser {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if err := h(w, r); err != nil {
				reply(w, http.StatusBadRequest, errorBody(err))
				return
			}
			reply(w, http.StatusOK, g.Status())
		}
	}
	mux.HandleFunc("GET /local/grafana", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, g.Status())
	})
	mux.HandleFunc("PUT /local/grafana", guard(g.put))
	mux.HandleFunc("DELETE /local/grafana", guard(g.remove))
	mux.Handle("/", next)
	return localOnly(logger, withActor(mux))
}
