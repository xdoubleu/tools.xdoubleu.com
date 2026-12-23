// Package videofetch reads the title and description of a YouTube video, the
// only short-form source whose recipe text is reachable from a datacenter IP
// without a login or API key.
package videofetch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"tools.xdoubleu.com/apps/recipes/api/internal/services"
	"tools.xdoubleu.com/internal/kit/safedial"
	"tools.xdoubleu.com/internal/platform/communication/httptools"
)

const (
	youtubeBaseURL = "https://www.youtube.com"
	requestTimeout = httptools.UpstreamTimeout
	maxRedirects   = 3
	maxBodyBytes   = 5 << 20

	// The watch page and player endpoint hit a bot wall from datacenter IPs;
	// the web client's "next" endpoint still returns the description.
	nextBody = `{"videoId":%q,"context":{"client":` +
		`{"clientName":"WEB","clientVersion":"2.20240726.00.00","hl":"en"}}}`
)

var videoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// Fetcher fetches video text through safedial.
type Fetcher struct {
	http    *http.Client
	baseURL string
}

// New returns a Fetcher; allowPrivate must be false in production.
func New(allowPrivate bool) *Fetcher {
	return &Fetcher{
		http:    safedial.Client(requestTimeout, maxRedirects, allowPrivate),
		baseURL: youtubeBaseURL,
	}
}

// Fetch returns the title and description of the video at rawURL.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (*services.Video, error) {
	id, err := youTubeID(rawURL)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		f.baseURL+"/youtubei/v1/next?prettyPrint=false",
		bytes.NewBufferString(fmt.Sprintf(nextBody, id)))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", services.ErrVideoFetch, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := f.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", services.ErrVideoFetch, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", services.ErrVideoFetch, resp.StatusCode)
	}

	var next nextResponse
	if err = json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).
		Decode(&next); err != nil {
		return nil, fmt.Errorf("%w: %w", services.ErrVideoFetch, err)
	}

	video := next.video()
	if video.Title == "" && video.Description == "" {
		return nil, services.ErrVideoNotFound
	}
	video.URL = youtubeBaseURL + "/watch?v=" + id
	return video, nil
}

// youTubeID extracts the video id from a shorts, watch or youtu.be URL.
func youTubeID(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("%w: %s", services.ErrVideoUnsupportedURL, rawURL)
	}

	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	var id string
	switch host {
	case "instagram.com":
		return "", services.ErrVideoInstagram
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "m.youtube.com":
		if rest, ok := strings.CutPrefix(u.Path, "/shorts/"); ok {
			id = strings.Trim(rest, "/")
		} else if u.Path == "/watch" {
			id = u.Query().Get("v")
		}
	}
	if !videoIDPattern.MatchString(id) {
		return "", fmt.Errorf("%w: %s", services.ErrVideoUnsupportedURL, rawURL)
	}
	return id, nil
}

type nextResponse struct {
	Contents struct {
		TwoColumnWatchNextResults struct {
			Results struct {
				Results struct {
					Contents []struct {
						Primary *struct {
							Title struct {
								Runs []struct {
									Text string `json:"text"`
								} `json:"runs"`
							} `json:"title"`
						} `json:"videoPrimaryInfoRenderer"`
						Secondary *struct {
							AttributedDescription struct {
								Content string `json:"content"`
							} `json:"attributedDescription"`
						} `json:"videoSecondaryInfoRenderer"`
					} `json:"contents"`
				} `json:"results"`
			} `json:"results"`
		} `json:"twoColumnWatchNextResults"`
	} `json:"contents"`
}

func (r nextResponse) video() *services.Video {
	//nolint:exhaustruct // URL is set by the caller
	video := &services.Video{Platform: "youtube"}
	for _, c := range r.Contents.TwoColumnWatchNextResults.Results.Results.Contents {
		if c.Primary != nil {
			var title strings.Builder
			for _, run := range c.Primary.Title.Runs {
				title.WriteString(run.Text)
			}
			video.Title = title.String()
		}
		if c.Secondary != nil {
			video.Description = c.Secondary.AttributedDescription.Content
		}
	}
	return video
}
