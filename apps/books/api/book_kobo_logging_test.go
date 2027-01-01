package books_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/apps/books/api/internal/services/kobodevices"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

// registerDeviceReturningID returns a new device's token and ID.
func registerDeviceReturningID(t *testing.T, ownerID string) (string, string) {
	t.Helper()
	rawToken := uuid.NewString()
	device, err := testApp.TestSeeds().Services.Kobo.RegisterKoboDevice(
		context.Background(), ownerID, "Test Kobo", rawToken,
	)
	require.NoError(t, err)
	rememberKoboOwner(rawToken, ownerID)
	return rawToken, device.ID
}

func TestKoboLogging_DisabledCapturesNothing(t *testing.T) {
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)

	rawToken, deviceID := registerDeviceReturningID(t, "kobo-log-off-"+uuid.NewString())

	resp, err := http.DefaultClient.Do(
		koboReq(t, http.MethodGet, koboURL(ts, rawToken, "/v1/library/sync"), nil),
	)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	assert.Empty(t, testApp.TestSeeds().Services.KoboLog.List(deviceID),
		"nothing must be captured while logging is disabled")
}

func TestKoboLogging_CapturesSyncRequestAndResponse(t *testing.T) {
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)

	rawToken, deviceID := registerDeviceReturningID(
		t,
		"kobo-log-sync-"+uuid.NewString(),
	)
	testApp.TestSeeds().Services.KoboLog.SetEnabled(deviceID, true)
	t.Cleanup(
		func() { testApp.TestSeeds().Services.KoboLog.SetEnabled(deviceID, false) },
	)

	resp, err := http.DefaultClient.Do(
		koboReq(t, http.MethodGet, koboURL(ts, rawToken, "/v1/library/sync"), nil),
	)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	e := waitForLogEntry(t, testApp, deviceID, "/v1/library/sync")
	assert.Equal(t, http.MethodGet, e.Method)
	assert.True(t, strings.HasSuffix(e.Path, "/v1/library/sync"))
	assert.NotContains(t, e.Path, rawToken,
		"the device's live sync token must never appear in captured logs")
	assert.Equal(t, http.StatusOK, e.Status)
	assert.NotEmpty(t, e.ResponseBody)
}

func TestKoboLogging_CapturesPutRequestBody(t *testing.T) {
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)

	owner := "kobo-log-put-" + uuid.NewString()
	rawToken, bookID := setupKoboSyncBook(t, owner)

	devices, err := testApp.TestSeeds().Services.Kobo.ListKoboDevices(
		context.Background(),
		owner,
	)
	require.NoError(t, err)
	require.Len(t, devices, 1)
	deviceID := devices[0].ID
	testApp.TestSeeds().Services.KoboLog.SetEnabled(deviceID, true)
	t.Cleanup(
		func() { testApp.TestSeeds().Services.KoboLog.SetEnabled(deviceID, false) },
	)

	body := `{"ReadingStates":[{"CurrentBookmark":` +
		`{"ProgressPercent":50,"Location":"chap-2"}}]}`
	resp, err := http.DefaultClient.Do(koboReq(t, http.MethodPut,
		koboURL(ts, rawToken, "/v1/library/"+bookID.String()+"/state"),
		[]byte(body)))
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// The append happens after the response is written; poll.
	var entry kobodevices.LogEntry
	require.Eventually(t, func() bool {
		for _, e := range testApp.TestSeeds().Services.KoboLog.List(deviceID) {
			if e.Method == http.MethodPut &&
				strings.Contains(e.RequestBody, "ProgressPercent") {
				entry = e
				return true
			}
		}
		return false
	}, time.Second, 10*time.Millisecond, "PUT state request body must be captured")
	assert.Contains(t, entry.RequestBody, "chap-2")
	assert.Equal(t, http.StatusOK, entry.Status)
}

// TestKoboLogging_BodyCaptureCapped: capture is capped while the handler still
// gets the full body.
func TestKoboLogging_BodyCaptureCapped(t *testing.T) {
	ts := httptest.NewServer(getRoutes())
	t.Cleanup(ts.Close)

	owner := "kobo-log-cap-" + uuid.NewString()
	rawToken, bookID := setupKoboSyncBook(t, owner)

	devices, err := testApp.TestSeeds().Services.Kobo.ListKoboDevices(
		context.Background(),
		owner,
	)
	require.NoError(t, err)
	require.Len(t, devices, 1)
	deviceID := devices[0].ID
	testApp.TestSeeds().Services.KoboLog.SetEnabled(deviceID, true)
	t.Cleanup(
		func() { testApp.TestSeeds().Services.KoboLog.SetEnabled(deviceID, false) },
	)

	huge := strings.Repeat("x", 200*1024)
	body := `{"ReadingStates":[{"CurrentBookmark":` +
		`{"ProgressPercent":50,"Location":"` + huge + `"}}]}`
	resp, err := http.DefaultClient.Do(koboReq(t, http.MethodPut,
		koboURL(ts, rawToken, "/v1/library/"+bookID.String()+"/state"),
		[]byte(body)))
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// The append happens after the response is written; poll.
	const cap64KiB = 64 * 1024
	var entry kobodevices.LogEntry
	require.Eventually(t, func() bool {
		for _, e := range testApp.TestSeeds().Services.KoboLog.List(deviceID) {
			if e.Method == http.MethodPut {
				entry = e
				return true
			}
		}
		return false
	}, time.Second, 10*time.Millisecond, "PUT must be captured")
	assert.LessOrEqual(t, len(entry.RequestBody), cap64KiB,
		"captured request body must be capped")
	assert.NotEmpty(t, entry.RequestBody)
}

// enableUpstreamLogging registers a device on app and turns logging on.
func enableUpstreamLogging(
	t *testing.T,
	app *books.Books,
	owner string,
) (string, string) {
	t.Helper()
	rawToken := uuid.NewString()
	device, err := app.TestSeeds().Services.Kobo.RegisterKoboDevice(
		context.Background(), owner, "Test Kobo", rawToken,
	)
	require.NoError(t, err)
	rememberKoboOwner(rawToken, owner)
	app.TestSeeds().Services.KoboLog.SetEnabled(device.ID, true)
	return rawToken, device.ID
}

// waitForLogEntry polls for the device's first entry on path; the append
// happens after the response is written.
func waitForLogEntry(
	t *testing.T,
	app *books.Books,
	deviceID, pathSuffix string,
) kobodevices.LogEntry {
	t.Helper()
	var entry kobodevices.LogEntry
	require.Eventually(t, func() bool {
		for _, e := range app.TestSeeds().Services.KoboLog.List(deviceID) {
			if strings.HasSuffix(e.Path, pathSuffix) {
				entry = e
				return true
			}
		}
		return false
	}, time.Second, 10*time.Millisecond, "%s must be captured", pathSuffix)
	return entry
}

func assertNoCredentialHeaders(t *testing.T, e kobodevices.LogEntry) {
	t.Helper()
	for _, m := range []map[string]string{
		e.RequestHeaders, e.ResponseHeaders, e.UpstreamHeaders,
	} {
		for k, v := range m {
			assert.NotContains(t, []string{"authorization", "cookie", "set-cookie"}, k)
			assert.NotContains(t, v, "secret")
		}
	}
}

func TestKoboLogging_SyncRecordsAllowlistedHeaders(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("x-kobo-sync", "continue")
			w.Header().Set("x-kobo-sync-mode", "delta")
			w.Header().Set("x-kobo-synctoken", "upstream-token")
			w.Header().Set("Set-Cookie", "session=secret")
			_, _ = w.Write([]byte("[]"))
		},
	))
	t.Cleanup(upstream.Close)

	app := newAppWithKoboUpstream(t, upstream.URL)
	ts := httptest.NewServer(gatetest.BuildMux(app))
	t.Cleanup(ts.Close)

	rawToken, deviceID := enableUpstreamLogging(
		t,
		app,
		"kobo-log-hdr-"+uuid.NewString(),
	)

	req := koboReq(t, http.MethodGet, koboURL(ts, rawToken, "/v1/library/sync"), nil)
	req.Header.Set("x-kobo-synctoken", "device-token")
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Cookie", "session=secret")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	e := waitForLogEntry(t, app, deviceID, "/v1/library/sync")
	assert.Equal(t,
		map[string]string{"x-kobo-synctoken": "device-token"}, e.RequestHeaders)
	assert.Equal(t, map[string]string{
		"x-kobo-sync":      "continue",
		"x-kobo-sync-mode": "delta",
		"x-kobo-synctoken": "upstream-token",
	}, e.UpstreamHeaders)
	assert.Equal(t, "continue", e.ResponseHeaders["x-kobo-sync"],
		"the response map must show what the device actually received")
	assertNoCredentialHeaders(t, e)
}

func TestKoboLogging_ProxyRecordsUpstreamHeaders(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Encoding", "identity")
			w.Header().Set("Set-Cookie", "session=secret")
			_, _ = w.Write([]byte(`"firmware-ok"`))
		},
	))
	t.Cleanup(upstream.Close)

	app := newAppWithKoboUpstream(t, upstream.URL)
	ts := httptest.NewServer(gatetest.BuildMux(app))
	t.Cleanup(ts.Close)

	rawToken, deviceID := enableUpstreamLogging(
		t,
		app,
		"kobo-log-proxy-"+uuid.NewString(),
	)

	req := koboReq(t, http.MethodGet, koboURL(ts, rawToken, "/v1/UpgradeCheck"), nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	e := waitForLogEntry(t, app, deviceID, "/v1/UpgradeCheck")
	want := map[string]string{"content-encoding": "identity"}
	assert.Equal(t, want, e.UpstreamHeaders)
	assert.Equal(t, want, e.ResponseHeaders)
	assert.Empty(t, e.RequestHeaders)
	assertNoCredentialHeaders(t, e)
}
