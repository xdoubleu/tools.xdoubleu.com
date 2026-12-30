// Package alertstest sets up Alerts on the test database, with a made-up
// internet.
package alertstest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	alerts "tools.xdoubleu.com/apps/alerts/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/testhelper"
)

// UserID is the signed-in visitor used by tests.
const UserID = "4001e9cf-3fbe-4b09-863f-bd1654cfbf76"

// Request is what another service was asked.
type Request struct {
	*http.Request
	Sent string
}

// Internet answers for Todos hooks and Slack, by "METHOD host/path".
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
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Request:    r, Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{"Content-Type": {"application/json"}},
	}, nil
}

// AskedAt returns what was sent to one address.
func (i *Internet) AskedAt(what string) []Request {
	i.mu.Lock()
	defer i.mu.Unlock()
	var found []Request
	for _, r := range i.Asked {
		if r.Method+" "+r.URL.Host+r.URL.Path == what {
			found = append(found, r)
		}
	}
	return found
}

// Env has everything set up.
func Env() map[string]string {
	return map[string]string{
		// 32 zeros.
		"ENCRYPTION_KEY": "MDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDA=",
	}
}

// DB is the test database with a fresh alerts schema.
func DB() postgres.DB {
	db := testhelper.ConnectTestDB(testhelper.NewTestConfig().DBDsn)
	ctx := context.Background()
	if _, err := db.Exec(ctx, "DROP SCHEMA IF EXISTS alerts CASCADE"); err != nil {
		panic(err)
	}
	if err := New(db, Env(), nil).ApplyMigrations(ctx, db); err != nil {
		panic(err)
	}
	// service.Run creates the job-runs table before it calls Start.
	if err := jobqueue.CreateTable(ctx, db); err != nil {
		panic(err)
	}
	return db
}

// New returns the app with the settings of env and only this internet.
func New(
	db postgres.DB, env map[string]string, internet *Internet,
) *alerts.Alerts {
	set, err := alerts.ReadSettings(func(name string) string { return env[name] })
	if err != nil {
		panic(err)
	}
	if internet != nil {
		set.Client.Transport = internet
	}
	return alerts.New(context.Background(), logging.NewNopLogger(), set, db)
}
