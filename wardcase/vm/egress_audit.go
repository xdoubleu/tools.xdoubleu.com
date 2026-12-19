package vm

import (
	"context"
	"net/http"
	"time"
)

const (
	// AuditProdURL, AuditGoVulnURL and AuditNPMURL are the upstreams of the audit routes.
	AuditProdURL    = "https://tools.xdoubleu.com"
	AuditGoVulnURL  = "https://vuln.go.dev"
	AuditNPMURL     = "https://registry.npmjs.org/-/npm/v1/security"
	auditProdPrefix = "/audit-prod/"
	// auditInterval is the least time between two requests to production (2 rps).
	auditInterval = 500 * time.Millisecond
)

// AuditRoutes are the extra fixed routes of the prod-pentest routine (docs/engineering/wardcase.md):
// production at /audit-prod/, the Go vulnerability database at /audit-govuln/ and
// npm's advisory endpoint at /audit-npm/. Only the runner sets them, by routine name.
type AuditRoutes struct {
	// Prod, GoVuln and NPM override the upstreams; empty means the defaults.
	Prod   string
	GoVuln string
	NPM    string
	// Interval overrides the least time between production requests; zero means 500ms.
	Interval time.Duration
}

// pace serialises a route's requests and spaces their starts by gap.
type pace struct {
	slot chan struct{}
	gap  time.Duration
	last time.Time
}

func newPace(gap time.Duration) *pace {
	return &pace{slot: make(chan struct{}, 1), gap: gap, last: time.Time{}}
}

// acquire waits for the previous request to finish and the gap to pass, and returns
// the release, or false when ctx ends first.
func (p *pace) acquire(ctx context.Context) (func(), bool) {
	select {
	case p.slot <- struct{}{}:
	case <-ctx.Done():
		return nil, false
	}
	if wait := time.Until(p.last.Add(p.gap)); wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			<-p.slot
			return nil, false
		}
	}
	p.last = time.Now()
	return func() { <-p.slot }, true
}

// addAudit adds the audit routes: read-only except npm's bulk advisory POST, and the
// VM's own Authorization passes through to production (the pentest account's).
func (p *EgressProxy) addAudit(a *AuditRoutes) error {
	if a == nil {
		return nil
	}
	gap := a.Interval
	if gap == 0 {
		gap = auditInterval
	}
	for _, r := range []struct {
		name, prefix, base string
		readOnly           bool
		pace               *pace
	}{
		{"audit-prod", auditProdPrefix, orDefault(a.Prod, AuditProdURL), true, newPace(gap)},
		{"audit-govuln", "/audit-govuln/", orDefault(a.GoVuln, AuditGoVulnURL), true, nil},
		{"audit-npm", "/audit-npm/", orDefault(a.NPM, AuditNPMURL), false, nil},
	} {
		if err := p.addRoute(r.name, r.prefix, false, r.base, nil, nil); err != nil {
			return err
		}
		rt := &p.routes[len(p.routes)-1]
		rt.readOnly = r.readOnly
		rt.pace = r.pace
	}
	return nil
}

// npmAuditAllowed reports whether a request to the npm audit route is one of the two
// advisory calls `npm audit` makes.
func npmAuditAllowed(method, rest string) bool {
	return method == http.MethodPost &&
		(rest == "/advisories/bulk" || rest == "/audits/quick" || rest == "/audits")
}

// auditGate applies the audit routes' extra rules: npm's two advisory calls only,
// and one production request at a time. The release is never nil when ok.
func (p *EgressProxy) auditGate(
	w http.ResponseWriter, r *http.Request, rt *route, rest string,
) (func(), bool) {
	if rt.name == "audit-npm" && !npmAuditAllowed(r.Method, rest) {
		http.Error(w, "not allowed", http.StatusForbidden)
		return nil, false
	}
	if rt.pace == nil {
		return func() {}, true
	}
	release, got := rt.pace.acquire(r.Context())
	if !got {
		http.Error(w, "request cancelled", http.StatusServiceUnavailable)
		return nil, false
	}
	return release, true
}
