package vm_test

import (
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/vm"
)

func auditProxy(t *testing.T, interval time.Duration) (*vm.EgressProxy, *upstream) {
	t.Helper()
	return proxyFor(t, func(c *vm.EgressConfig) {
		c.Audit = &vm.AuditRoutes{
			Prod: c.Server + "/prod", GoVuln: c.Server + "/govuln",
			NPM: c.Server + "/npm-sec", Interval: interval,
		}
	})
}

func TestOtherJobsGetNoAuditRoute(t *testing.T) {
	p, up := proxyFor(t, nil)
	paths := []string{"/audit-prod/", "/audit-govuln/x", "/audit-npm/advisories/bulk"}
	for _, path := range paths {
		assert.Equal(t, http.StatusForbidden, do(t, p, http.MethodGet, path, "", nil).Code)
	}
	assert.Nil(t, up.got)
}

func TestAuditRoutesReachTheirFixedUpstreams(t *testing.T) {
	p, up := auditProxy(t, time.Millisecond)

	rec := do(t, p, http.MethodGet, "/audit-prod/robots.txt", "",
		map[string]string{"Authorization": "Bearer pentest"})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/prod/robots.txt", up.got.URL.Path)
	assert.Equal(t, "Bearer pentest", up.got.Header.Get("Authorization"))
	assert.Empty(t, rec.Header().Get("Set-Cookie"))

	do(t, p, http.MethodGet, "/audit-govuln/index/db.json", "", nil)
	assert.Equal(t, "/govuln/index/db.json", up.got.URL.Path)

	rec = do(t, p, http.MethodPost, "/audit-npm/advisories/bulk", "{}", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/npm-sec/advisories/bulk", up.got.URL.Path)
}

func TestAuditRoutesRefuseWhatTheyDoNotNeed(t *testing.T) {
	p, up := auditProxy(t, time.Millisecond)
	assert.Equal(t, http.StatusMethodNotAllowed,
		do(t, p, http.MethodPost, "/audit-prod/api/x", "{}", nil).Code)
	assert.Equal(t, http.StatusMethodNotAllowed,
		do(t, p, http.MethodPost, "/audit-govuln/x", "{}", nil).Code)
	assert.Equal(t, http.StatusForbidden,
		do(t, p, http.MethodGet, "/audit-npm/advisories/bulk", "", nil).Code)
	assert.Equal(t, http.StatusForbidden,
		do(t, p, http.MethodPost, "/audit-npm/other", "{}", nil).Code)
	assert.Nil(t, up.got)
}

func TestProdAuditRequestsAreSequentialAndRateLimited(t *testing.T) {
	const gap = 80 * time.Millisecond
	p, _ := auditProxy(t, gap)

	var wg sync.WaitGroup
	var starts atomic.Int64
	start := time.Now()
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := do(t, p, http.MethodGet, "/audit-prod/x", "", nil)
			assert.Equal(t, http.StatusOK, rec.Code)
			starts.Add(1)
		}()
	}
	wg.Wait()
	require.EqualValues(t, 4, starts.Load())
	assert.GreaterOrEqual(t, time.Since(start), 3*gap, "4 requests need 3 gaps")
}
