package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/domain"
)

const testUserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

func connectServer(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(testApp.Routes())
	t.Cleanup(ts.Close)
	return ts
}

// doInProcess uses httptest.NewRecorder so it hits the 192.0.2.1 rate-limit
// bucket, not 127.0.0.1's.
func doInProcess(
	t *testing.T,
	method, target string,
	body string,
	contentType string,
	cookies ...*http.Cookie,
) *httptest.ResponseRecorder {
	t.Helper()

	var reqBody strings.Reader
	if body != "" {
		reqBody = *strings.NewReader(body)
	}

	req := httptest.NewRequest(method, target, &reqBody)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}

	rr := httptest.NewRecorder()
	testApp.Routes().ServeHTTP(rr, req)
	return rr
}

// withCookies returns ctx carrying the given cookies as the request Cookie
// header of the next client call.
func withCookies(ctx context.Context, cookies ...http.Cookie) context.Context {
	var parts []string
	for _, c := range cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return withCookieValue(ctx, strings.Join(parts, "; "))
}

func withCookieValue(ctx context.Context, value string) context.Context {
	ctx, info := connect.NewClientContext(ctx)
	info.RequestHeader().Set("Cookie", value)
	return ctx
}

func promoteToAdmin(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, testApp.appUsersRepo.Upsert(ctx, testUserID, "user@example.com"))
	require.NoError(t, testApp.appUsersRepo.SetRole(ctx, testUserID, domain.RoleAdmin))
}

func demoteToUser(t *testing.T) {
	t.Helper()
	require.NoError(t,
		testApp.appUsersRepo.SetRole(context.Background(), testUserID, domain.RoleUser))
}

// promoteWithApps makes the test user an admin who also holds these grants: being
// an admin opens no app.
func promoteWithApps(t *testing.T, apps ...string) {
	t.Helper()
	promoteToAdmin(t)
	for _, app := range apps {
		grantAppAccess(t, testUserID, app)
		t.Cleanup(func() { revokeAppAccess(t, app) })
	}
}

func promoteToFactoryAdmin(t *testing.T) {
	t.Helper()
	promoteWithApps(t, "factory", "factory_admin")
}

func grantAppAccess(t *testing.T, userID, appName string) {
	t.Helper()
	require.NoError(t, testApp.appUsersRepo.SetAppAccess(
		context.Background(), userID, appName, true,
	))
}

func revokeAppAccess(t *testing.T, appName string) {
	t.Helper()
	require.NoError(t, testApp.appUsersRepo.SetAppAccess(
		context.Background(), testUserID, appName, false,
	))
}
