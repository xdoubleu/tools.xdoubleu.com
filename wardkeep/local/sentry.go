package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	secretSentry     = "sentry-token"
	sentryCloud      = "https://sentry.io"
	sentryTimeout    = 10 * time.Second
	sentryRedirects  = 3
	sentryMaxBody    = 4 << 20
	sentrySourceName = "Sentry"
	schemeHTTPS      = "https"
	levelError       = "error"
)

// ErrSourceOff is what a MonitoringSource returns while it is not set up; the
// page leaves it out.
var ErrSourceOff = errors.New("monitoring source is off")

var (
	errBadSentry = errors.New("Sentry needs an https base URL, an organization " +
		"and project slugs")
	errBlockedAddress = errors.New("connection to non-public address blocked")
	slugRe            = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// SentryConfig is the Sentry connector's config; its auth token (event:read)
// lives in the Keychain.
type SentryConfig struct {
	// BaseURL is a self-hosted Sentry; empty means sentry.io.
	BaseURL  string   `json:"baseUrl,omitempty"`
	Org      string   `json:"org,omitempty"`
	Projects []string `json:"projects,omitempty"`
}

func (c SentryConfig) base() string {
	if c.BaseURL == "" {
		return sentryCloud
	}
	return strings.TrimRight(c.BaseURL, "/")
}

// Valid reports whether the config is usable.
func (c SentryConfig) Valid() bool {
	u, err := url.Parse(c.base())
	if err != nil || u.Scheme != schemeHTTPS || u.Host == "" || u.RawQuery != "" ||
		!slugRe.MatchString(c.Org) || len(c.Projects) == 0 {
		return false
	}
	for _, p := range c.Projects {
		if !slugRe.MatchString(p) {
			return false
		}
	}
	return true
}

// publicIP mirrors the api's safedial.IsPublic, which this module may not import.
func publicIP(host string) bool {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	for _, p := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15",
		"240.0.0.0/4", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16",
	} {
		if netip.MustParsePrefix(p).Contains(ip) {
			return false
		}
	}
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast()
}

// SafeClient is an http.Client that refuses non-public IPs on every dial, so
// redirects and DNS rebinding cannot reach the local network. allowPrivate is
// for tests that serve from loopback.
func SafeClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{ //nolint:exhaustruct // defaults are fine
		Timeout: sentryTimeout, KeepAlive: 30 * time.Second, //nolint:mnd // net/http's own
	}
	if !allowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil || !publicIP(host) {
				return fmt.Errorf("%w: %s", errBlockedAddress, address)
			}
			return nil
		}
	}
	tr := &http.Transport{
		DialContext: dialer.DialContext, TLSHandshakeTimeout: sentryTimeout,
	}
	return &http.Client{
		Timeout: sentryTimeout, Transport: tr,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= sentryRedirects {
				return fmt.Errorf("stopped after %d redirects", sentryRedirects)
			}
			return nil
		},
	}
}

// SentrySource lists the unresolved issues of the configured projects.
type SentrySource struct {
	Config func() SentryConfig
	Token  func() (string, error)
	Client *http.Client
}

// Name implements MonitoringSource.
func (SentrySource) Name() string { return sentrySourceName }

type sentryIssue struct {
	Title     string    `json:"title"`
	Level     string    `json:"level"`
	Permalink string    `json:"permalink"`
	FirstSeen time.Time `json:"firstSeen"`
	ShortID   string    `json:"shortId"`
}

// Issues implements MonitoringSource.
func (s SentrySource) Issues(ctx context.Context) ([]Issue, error) {
	cfg := s.Config()
	if !cfg.Valid() {
		return nil, ErrSourceOff
	}
	token, err := s.Token()
	if errors.Is(err, ErrNoSecret) {
		return nil, ErrSourceOff
	}
	if err != nil {
		return nil, err
	}
	var out []Issue
	for _, project := range cfg.Projects {
		issues, perr := s.project(ctx, cfg, project, token)
		if perr != nil {
			return out, fmt.Errorf("sentry %s: %w", project, perr)
		}
		out = append(out, issues...)
	}
	return out, nil
}

func (s SentrySource) project(
	ctx context.Context, cfg SentryConfig, project, token string,
) ([]Issue, error) {
	u := fmt.Sprintf("%s/api/0/projects/%s/%s/issues/?query=%s", cfg.base(),
		url.PathEscape(cfg.Org), url.PathEscape(project),
		url.QueryEscape("is:unresolved"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err //nolint:wrapcheck // names itself
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := s.Client.Do(req)
	if err != nil {
		return nil, err //nolint:wrapcheck // names itself
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %s", res.Status)
	}
	var raw []sentryIssue
	body := io.LimitReader(res.Body, sentryMaxBody)
	if err = json.NewDecoder(body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("read issues: %w", err)
	}
	out := make([]Issue, 0, len(raw))
	for _, r := range raw {
		sev := SeverityWarning
		if r.Level == levelError || r.Level == "fatal" {
			sev = SeverityError
		}
		out = append(out, Issue{
			Source: sentrySourceName, Title: project + ": " + r.Title, Severity: sev,
			Link: webLink(r.Permalink), Since: r.FirstSeen,
		})
	}
	return out, nil
}

// webLink keeps only http(s) links, as the page renders them as hrefs.
func webLink(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != schemeHTTPS && u.Scheme != "http") {
		return "/"
	}
	return raw
}
