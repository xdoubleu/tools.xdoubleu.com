// Package connectionstest sets up Connections on the test database, with a made-up
// internet.
package connectionstest

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"

	connections "tools.xdoubleu.com/apps/connections/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// Request is what another service was asked.
type Request struct {
	*http.Request
	Sent string
}

// Internet answers for the other services, by "METHOD host/path".
type Internet struct {
	mu      sync.Mutex
	Answers map[string]func(Request) (int, string)
	Asked   []Request
}

// RoundTrip answers 500 for what the test doesn't expect.
func (i *Internet) RoundTrip(r *http.Request) (*http.Response, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	asked := Request{Request: r, Sent: ""}
	if r.Body != nil {
		sent, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		asked.Sent = string(sent)
	}
	i.Asked = append(i.Asked, asked)
	status, body := http.StatusInternalServerError, "unexpected"
	if answer, ok := i.Answers[r.Method+" "+r.URL.Host+r.URL.Path]; ok {
		status, body = answer(asked)
	}
	return &http.Response{
		StatusCode: status, Request: r, Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{"Content-Type": {"application/json"}},
	}, nil
}

// Env has everything set up.
func Env() map[string]string {
	return map[string]string{
		// 32 zeros.
		"ENCRYPTION_KEY":          "MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA=",
		"GITHUB_CLIENT_ID":        "github-id",
		"GITHUB_CLIENT_SECRET":    "github-secret",
		"SENTRY_CLIENT_ID":        "sentry-id",
		"SENTRY_CLIENT_SECRET":    "sentry-secret",
		"TODOIST_CLIENT_ID":       "todoist-id",
		"TODOIST_CLIENT_SECRET":   "todoist-secret",
		"POCKET_ID_ADDRESS":       "http://pocket-id",
		"POCKET_ID_URL":           "http://pocket-id",
		"POCKET_ID_CLIENT_ID":     "client-id",
		"POCKET_ID_CLIENT_SECRET": "client-secret",
		"SLACK_BOT_TOKEN":         "slack-token",
		"SLACK_SIGNING_SECRET":    "slack-secret",
		"RESEND_API_KEY":          "mail-key",
		"EMAIL_FROM":              "apps@example.com",
	}
}

// DB is the test database with a fresh connections schema.
func DB() postgres.DB {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	ctx := context.Background()
	if _, err := db.Exec(ctx, "DROP SCHEMA IF EXISTS connections CASCADE"); err != nil {
		panic(err)
	}
	if err := New(db, Env(), nil).ApplyMigrations(ctx, db); err != nil {
		panic(err)
	}
	return db
}

// New returns the app with the settings of env and only this internet.
func New(
	db postgres.DB, env map[string]string, internet *Internet,
) *connections.Connections {
	set, err := connections.ReadSettings(func(name string) string { return env[name] })
	if err != nil {
		panic(err)
	}
	set.Client.Transport = internet
	return connections.New(context.Background(), logging.NewNopLogger(), set, db)
}
