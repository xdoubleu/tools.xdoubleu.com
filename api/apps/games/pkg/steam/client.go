package steam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"tools.xdoubleu.com/internal/kit/httpclient"
	httptools "tools.xdoubleu.com/internal/platform/communication/httptools"
)

const BaseURLRESTAPI = "http://api.steampowered.com"

const (
	requestTimeout = 15 * time.Second
	// maxAttempts bounds the tries of one request that keeps getting a 429.
	maxAttempts = 3
	// retryWait is the wait after a 429 without a Retry-After; it doubles.
	retryWait    = 10 * time.Second
	maxRetryWait = 30 * time.Second
)

// ErrNoData means Steam has nothing to give for the request: a private
// profile, or an app without stats, achievements or a listing.
var ErrNoData = errors.New("steam: no data")

// StatusError is a non-2xx answer from the Steam API.
type StatusError struct {
	Endpoint string
	Status   int
	Body     string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf(
		"%s: request failed with status code %d and response body: %s",
		e.Endpoint, e.Status, e.Body,
	)
}

// noDataOr maps the 400 and 403 Steam answers for a private profile or an app
// without the requested data to ErrNoData; any other error passes through.
func noDataOr(err error) error {
	var statusErr *StatusError
	if errors.As(err, &statusErr) &&
		(statusErr.Status == http.StatusBadRequest ||
			statusErr.Status == http.StatusForbidden) {
		return fmt.Errorf("%w: %w", ErrNoData, err)
	}
	return err
}

type client struct {
	apiToken string
	baseURL  string
	http     *httpclient.Client
}

func New(logger *slog.Logger, apiToken string) Client {
	return client{
		apiToken: apiToken,
		baseURL:  BaseURLRESTAPI,
		http:     httpclient.New(httpConfig(logger)),
	}
}

// httpConfig retries only a 429, waiting its capped Retry-After; a timeout or
// any other status is final.
func httpConfig(logger *slog.Logger) httpclient.Config {
	return httpclient.Config{
		Name:          "steam",
		Logger:        logger,
		Timeout:       requestTimeout,
		MaxAttempts:   maxAttempts,
		BackoffBase:   retryWait,
		BackoffCap:    maxRetryWait,
		MaxRetryAfter: maxRetryWait,
		Retry: func(status int, _ error) bool {
			return status == http.StatusTooManyRequests
		},
	}
}

func (client client) sendRequestAPI(
	ctx context.Context,
	endpoint string,
	query string,
	dst any,
) error {
	u, err := url.Parse(fmt.Sprintf("%s/%s", client.baseURL, endpoint))
	if err != nil {
		return err
	}

	u.RawQuery = query
	tempQuery := u.Query()
	tempQuery.Add("key", client.apiToken)
	u.RawQuery = tempQuery.Encode()

	res, err := client.http.Do(ctx, httpclient.NewRequest(http.MethodGet, u.String()))
	if err != nil {
		return err
	}

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return &StatusError{
			Endpoint: endpoint,
			Status:   res.StatusCode,
			Body:     res.Snippet(),
		}
	}

	return httptools.ReadJSON(bytes.NewReader(res.Body), dst)
}
