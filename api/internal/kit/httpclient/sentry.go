package httpclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/getsentry/sentry-go"
)

// Instrument returns a copy of hc whose requests are traced as Sentry
// http.client spans named after the upstream and reported as one issue per
// name when the upstream fails (5xx, 429 or a timeout). Clients built with
// [New] are instrumented already; use this for plain http.Clients that talk
// to a fixed host. Spans carry method, host and status only, never the path
// or query, so credentials in either stay out of Sentry.
func Instrument(name string, hc *http.Client) *http.Client {
	if hc == nil {
		hc = &http.Client{}
	}
	out := *hc
	out.Transport = spanTransport{name: name, base: hc.Transport, report: true}
	return &out
}

type spanTransport struct {
	name   string
	base   http.RoundTripper
	report bool
}

func (t spanTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}

	span := sentry.StartSpan(
		req.Context(), "http.client",
		sentry.WithDescription(fmt.Sprintf("%s: %s %s", t.name, req.Method, req.URL.Host)),
	)
	span.SetData("http.client.name", t.name)
	span.SetData("http.request.method", req.Method)
	span.SetData("server.address", req.URL.Host)
	defer span.Finish()

	res, err := base.RoundTrip(req.WithContext(span.Context()))
	status := 0
	if res != nil {
		status = res.StatusCode
		span.SetData("http.response.status_code", status)
		span.Status = sentry.HTTPtoSpanStatus(status)
	} else {
		span.Status = sentry.SpanStatusInternalError
	}
	if t.report {
		reportFailure(req.Context(), t.name, req.Method, req.URL.Host, status, err)
	}
	return res, err
}

// gatewayFailureThreshold is how many consecutive 502/503/504 responses from
// one upstream are tolerated before they are reported: a single blip is an
// outage the next poll tick absorbs.
const gatewayFailureThreshold = 3

//nolint:gochecknoglobals // per-upstream streaks are process-wide by design
var gatewayStreaks sync.Map // upstream name -> *gatewayStreak

type gatewayStreak struct {
	mu sync.Mutex
	n  int
}

// IsGatewayStatus reports whether status is a 502, 503 or 504.
func IsGatewayStatus(status int) bool {
	return status == http.StatusBadGateway ||
		status == http.StatusServiceUnavailable ||
		status == http.StatusGatewayTimeout
}

// quietGateway tracks consecutive gateway errors of upstream name and reports
// whether this one is still below the reporting threshold. Any other outcome
// resets the streak.
func quietGateway(name string, status int, err error) bool {
	v, _ := gatewayStreaks.LoadOrStore(name, &gatewayStreak{mu: sync.Mutex{}, n: 0})
	st, _ := v.(*gatewayStreak)
	st.mu.Lock()
	defer st.mu.Unlock()
	if err != nil || !IsGatewayStatus(status) {
		st.n = 0
		return false
	}
	st.n++
	return st.n < gatewayFailureThreshold
}

// reportFailure sends one Sentry event for a failed upstream call, grouped by
// client name so each upstream is its own issue.
func reportFailure(
	ctx context.Context, name, method, host string, status int, err error,
) {
	if quietGateway(name, status, err) {
		return
	}
	var cause string
	switch {
	case err != nil && IsTransient(err):
		cause = err.Error()
	case err == nil && IsRetryableStatus(status):
		cause = fmt.Sprintf("status %d", status)
	default:
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return
	}

	hub := sentry.GetHubFromContext(ctx)
	if hub == nil {
		hub = sentry.CurrentHub()
	}
	hub.WithScope(func(scope *sentry.Scope) {
		scope.SetFingerprint([]string{"upstream", name})
		scope.SetTag("upstream", name)
		scope.SetContext("upstream", sentry.Context{
			"method": method,
			"host":   host,
			"status": status,
		})
		hub.CaptureException(fmt.Errorf("upstream %s failed: %s", name, cause))
	})
}
