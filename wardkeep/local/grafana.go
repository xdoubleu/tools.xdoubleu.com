package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Secret names of the Grafana connector, in the app's Keychain namespace.
const (
	itemGrafanaURL   = "grafana-url"
	itemGrafanaToken = "grafana-token"

	schemeHTTP  = "http"
	grafanaName = "Grafana"
	// maxGrafanaBody caps what one rules response may weigh.
	maxGrafanaBody = 8 << 20
	rulesPath      = "/api/prometheus/grafana/api/v1/rules"
)

var (
	errBadGrafanaURL = errors.New("the Grafana URL must be an http(s) URL")
)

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
		client = SafeClient(false)
	}
	return &Grafana{secrets: secrets, client: client, now: time.Now}
}

// Name implements MonitoringSource.
func (*Grafana) Name() string { return grafanaName }

func (g *Grafana) creds() (string, string, error) {
	base, urlErr := g.secrets.Get(itemGrafanaURL)
	token, tokenErr := g.secrets.Get(itemGrafanaToken)
	if errors.Is(urlErr, ErrNoSecret) || errors.Is(tokenErr, ErrNoSecret) {
		return "", "", ErrSourceOff
	}
	if err := errors.Join(urlErr, tokenErr); err != nil {
		return "", "", err
	}
	return base, token, nil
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
	if err != nil || u.Host == "" || (u.Scheme != schemeHTTPS && u.Scheme != schemeHTTP) {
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
	//nolint:gosec // user-supplied URL, dialed through SafeClient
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
