package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/gen/auth/v1/authv1connect"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/communication/httptools"
	platformmcp "tools.xdoubleu.com/platform/api/mcp"
	obs "tools.xdoubleu.com/platform/api/obs"
)

// kamalDefaultResponseTimeout is Kamal's proxy.response_timeout when unset.
const kamalDefaultResponseTimeout = 30 * time.Second

func proxyResponseTimeout(t *testing.T) time.Duration {
	t.Helper()
	raw, err := os.ReadFile("../../config/deploy.api.yml")
	require.NoError(t, err)
	m := regexp.MustCompile(`(?m)^\s+response_timeout:\s*(\d+)\s*$`).FindSubmatch(raw)
	if m == nil {
		return kamalDefaultResponseTimeout
	}
	secs, err := strconv.Atoi(string(m[1]))
	require.NoError(t, err)
	return time.Duration(secs) * time.Second
}

// Each limit must fire before the one outside it: the outer one cuts the
// connection with no log.
func TestRequestBudgetFitsServerAndProxyTimeouts(t *testing.T) {
	proxy := proxyResponseTimeout(t)

	assert.Less(t, httptools.UpstreamTimeout, httptools.RequestBudget)
	assert.LessOrEqual(t,
		httptools.RequestBudget+httptools.WriteSlack, httpWriteTimeout)
	assert.Less(t, httpWriteTimeout, proxy)
	assert.Less(t, httptools.LongRequestBudget+httptools.WriteSlack, proxy)
}

func post(t *testing.T, srv *httptest.Server, path string) (string, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(
		context.Background(), http.MethodPost, srv.URL+path, strings.NewReader("{}"),
	)
	require.NoError(t, err)
	resp, err := srv.Client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}

// Through the real middleware chain, a long route's response outlives
// WriteTimeout and any other route's is still cut. A wrapper without Unwrap
// would leave the long route cut too.
func TestMiddlewareLongRouteOutlivesWriteTimeout(t *testing.T) {
	const writeTimeout = 100 * time.Millisecond
	late := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(3 * writeTimeout)
		_, _ = w.Write([]byte("ok"))
	})
	srv := httptest.NewUnstartedServer(testApp.middleware().Then(late))
	srv.Config.WriteTimeout = writeTimeout
	srv.Start()
	t.Cleanup(srv.Close)

	body, err := post(t, srv, factoryv1connect.RunnerServiceClaimJobProcedure)
	require.NoError(t, err)
	assert.Equal(t, "ok", body)

	_, err = post(t, srv, factoryv1connect.RunnerServiceCheckInProcedure)
	require.Error(t, err)
}

// Through production's middleware chain and the SDK's handler, an MCP tool
// call's context outlives RequestBudget and its response outlives
// WriteTimeout.
func TestMCPToolCallGetsLongBudget(t *testing.T) {
	const writeTimeout = 100 * time.Millisecond
	budgets := make(chan time.Duration, 1)
	srv := platformmcp.NewServer(logging.NewNopLogger(), appsMCPServerName)
	//nolint:exhaustruct // the name is all the tool needs
	mcp.AddTool(srv, &mcp.Tool{Name: "slow"}, func(
		ctx context.Context, _ *mcp.CallToolRequest, _ obs.NoArgs,
	) (*mcp.CallToolResult, any, error) {
		deadline, _ := ctx.Deadline()
		budgets <- time.Until(deadline)
		time.Sleep(3 * writeTimeout)
		//nolint:exhaustruct // an empty result
		return &mcp.CallToolResult{}, nil, nil
	})
	mux := http.NewServeMux()
	mux.Handle(appsMCPPath, platformmcp.StreamableHandler(logging.NewNopLogger(), srv))
	ts := httptest.NewUnstartedServer(throttledApp(t).middleware().Then(mux))
	ts.Config.WriteTimeout = writeTimeout
	ts.Start()
	t.Cleanup(ts.Close)

	session := mcpSession(t, ts.URL+appsMCPPath, "")
	//nolint:exhaustruct // the name is all the tool needs
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "slow"})
	require.NoError(t, err)
	assert.False(t, res.IsError, toolMessage(res, err))
	assert.Greater(t, <-budgets, httptools.RequestBudget)
}

// Only the routes that need it get the long budget.
func TestIsLongRequest(t *testing.T) {
	for path, want := range map[string]bool{
		appsMCPPath:              true,
		appsResourceMetadataPath: false,
		appsMCPPath + "/x":       false,
		"/books" + appsMCPPath:   false,
		// These hash ten recovery codes with bcrypt; the rest of auth is ordinary.
		authv1connect.AuthServiceMFAEnrollVerifyProcedure:         true,
		authv1connect.AuthServiceRegenerateRecoveryCodesProcedure: true,
		authv1connect.AuthServiceMFAEnrollProcedure:               false,
		authv1connect.AuthServiceMFAChallengeProcedure:            false,
		authv1connect.AuthServiceSignInProcedure:                  false,
		// The runner's heartbeat and job claim are held open for 20 seconds; its
		// other calls are ordinary.
		factoryv1connect.RunnerServiceHeartbeatProcedure:        true,
		factoryv1connect.RunnerServiceClaimJobProcedure:         true,
		factoryv1connect.RunnerServiceCheckInProcedure:          false,
		factoryv1connect.RunnerServiceCompleteJobProcedure:      false,
		factoryv1connect.RunnerServicePairProcedure:             false,
		factoryv1connect.RunnerAdminServiceListRunnersProcedure: false,
	} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		assert.Equal(t, want, isLongRequest(r), path)
	}
}
