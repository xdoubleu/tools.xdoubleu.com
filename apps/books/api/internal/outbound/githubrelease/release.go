// Package githubrelease reads Kobo Gateway release assets from GitHub.
package githubrelease

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/safedial"
)

const (
	defaultBaseURL  = "https://api.github.com"
	repoPath        = "/repos/xdoubleu/tools.xdoubleu.com/releases?per_page=30"
	tagPrefix       = "kobo-gateway-"
	defaultTTL      = 2 * time.Minute
	metaTimeout     = 10 * time.Second
	maxRedirects    = 5
	maxReleasesBody = 1 << 20
	userAgent       = "tools.xdoubleu.com reading-library bot"
)

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

// Options configures a release client. Tests point BaseURL at a fake API.
type Options struct {
	BaseURL string
	Env     string
	TTL     time.Duration
	Now     func() time.Time
	// AllowInsecureAssetHost is only for tests whose fake asset server is not github.com.
	AllowInsecureAssetHost bool
}

// Client finds the latest Kobo Gateway release asset and streams it.
type Client struct {
	baseURL string
	api     *http.Client
	stream  *http.Client
	ttl     time.Duration
	now     func() time.Time
	strict  bool

	mu       sync.Mutex
	releases []release
	fetched  time.Time
	valid    bool
}

// New returns the client for the real GitHub API.
func New(env string) *Client {
	return NewWith(Options{
		BaseURL: defaultBaseURL, Env: env, TTL: defaultTTL, Now: time.Now,
		AllowInsecureAssetHost: false,
	})
}

// NewWith returns a client with explicit options, for tests.
func NewWith(opts Options) *Client {
	baseURL := strings.TrimRight(opts.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = defaultTTL
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	api := safedial.Client(metaTimeout, maxRedirects, opts.Env != config.ProdEnv)
	stream := &http.Client{
		Transport:     api.Transport,
		CheckRedirect: api.CheckRedirect,
	}
	return &Client{
		baseURL: baseURL, api: api, stream: stream, ttl: ttl, now: now,
		strict: !opts.AllowInsecureAssetHost,
		mu:     sync.Mutex{}, releases: nil, fetched: time.Time{}, valid: false,
	}
}

// Open returns the body and size of the asset in the newest Kobo Gateway
// release that has it.
func (c *Client) Open(ctx context.Context, name string) (io.ReadCloser, int64, error) {
	releases, err := c.list(ctx)
	if err != nil {
		return nil, 0, err
	}
	location := ""
	for _, rel := range releases {
		if rel.Draft || rel.Prerelease || !strings.HasPrefix(rel.Tag, tagPrefix) {
			continue
		}
		for _, item := range rel.Assets {
			if item.Name == name {
				location = item.URL
				break
			}
		}
		if location != "" {
			break
		}
	}
	if location == "" {
		return nil, 0, domain.ErrUpdateAssetNotFound
	}
	if err = allowedAssetURL(location, c.strict); err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build update request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.stream.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fetch update asset: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_ = resp.Body.Close()
		return nil, 0, fmt.Errorf("fetch update asset: status %d", resp.StatusCode)
	}
	return resp.Body, resp.ContentLength, nil
}

func (c *Client) list(ctx context.Context) ([]release, error) {
	c.mu.Lock()
	if c.valid && c.now().Sub(c.fetched) < c.ttl {
		cached := c.releases
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()

	fetched, err := c.fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if c.valid {
			return c.releases, nil // stale release list keeps updates working
		}
		return nil, err
	}
	c.releases = fetched
	c.fetched = c.now()
	c.valid = true
	return fetched, nil
}

func (c *Client) fetch(ctx context.Context) ([]release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+repoPath, nil)
	if err != nil {
		return nil, fmt.Errorf("build releases request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.api.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list releases: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("list releases: status %d", resp.StatusCode)
	}
	var releases []release
	limited := io.LimitReader(resp.Body, maxReleasesBody)
	if err = json.NewDecoder(limited).Decode(&releases); err != nil {
		return nil, fmt.Errorf("decode releases: %w", err)
	}
	return releases, nil
}

func allowedAssetURL(raw string, strict bool) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return fmt.Errorf("unexpected update asset address")
	}
	if strict && (parsed.Scheme != "https" || parsed.Host != "github.com") {
		return fmt.Errorf("unexpected update asset address")
	}
	if !strict && parsed.Scheme != "https" && parsed.Scheme != "http" {
		return fmt.Errorf("unexpected update asset address")
	}
	return nil
}
