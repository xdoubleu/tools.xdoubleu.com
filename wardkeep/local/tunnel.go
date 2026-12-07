package local

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"tools.xdoubleu.com/wardkeep/relay"
)

const (
	secretRelayToken = "relay-token"
	secretRelayCode  = "relay-code"

	tunnelBackoff  = 5 * time.Second
	tunnelPollWait = 30 * time.Second
	maxTunnelBody  = 8 << 20
)

// tunnelProcedures is what the relay may call: reading the board, moving and
// editing tasks, and stopping a job. Settings, repos' writes and chats stay local.
func tunnelProcedure(path string) bool {
	switch path {
	case "/factory.v1.TaskService/ListTasks",
		"/factory.v1.TaskService/GetTask",
		"/factory.v1.TaskService/MoveTask",
		"/factory.v1.TaskService/UpdateTask",
		"/factory.v1.TaskService/AddComment",
		"/factory.v1.TaskService/StopJob",
		"/factory.v1.TaskService/ListJobEvents",
		"/factory.v1.RepoService/ListRepos":
		return true
	}
	return false
}

// tunnelAllowed reports whether a relayed request may reach the board: its
// pages and the procedures above, never the settings page.
func tunnelAllowed(method, path string) bool {
	path, _, _ = strings.Cut(path, "?")
	switch method {
	case http.MethodGet:
		return path != "/settings" && !strings.HasPrefix(path, "/settings/")
	case http.MethodPost:
		return tunnelProcedure(path)
	}
	return false
}

// PairRelay trades a pairing code for the relay's device token.
func PairRelay(
	ctx context.Context, client *http.Client, base, code string,
) (string, error) {
	body, _ := json.Marshal(relay.PairRequest{Code: code})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(base, "/")+"/pair", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("pair with the relay: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("pair with the relay: %s", resp.Status)
	}
	var out relay.PairResponse
	if err = json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("pair with the relay: %w", err)
	}
	return out.Token, nil
}

// relayToken is the stored device token, pairing first when the config carries
// a code the app has not used yet.
func relayToken(
	ctx context.Context, client *http.Client, cfg Config, secrets Secrets,
) (string, error) {
	used, _ := secrets.Get(secretRelayCode)
	if cfg.RelayCode != "" && cfg.RelayCode != used {
		token, err := PairRelay(ctx, client, cfg.Relay, cfg.RelayCode)
		if err != nil {
			return "", err
		}
		if err = secrets.Set(secretRelayToken, token); err != nil {
			return "", err
		}
		if err = secrets.Set(secretRelayCode, cfg.RelayCode); err != nil {
			return "", err
		}
		return token, nil
	}
	return secrets.Get(secretRelayToken)
}

// Tunnel answers the relay's queued requests with the local board; the board
// works the same with the relay down.
type Tunnel struct {
	Base    string
	Token   string
	Host    string
	Handler http.Handler
	Client  *http.Client
	Logger  *slog.Logger
	// Wait is the pause after a failed poll; zero means five seconds.
	Wait time.Duration
}

// Run polls until ctx ends, replaying each request against Handler.
func (t *Tunnel) Run(ctx context.Context) {
	wait := t.Wait
	if wait == 0 {
		wait = tunnelBackoff
	}
	for ctx.Err() == nil {
		req, err := t.poll(ctx)
		if err == nil && req == nil {
			continue
		}
		if err == nil {
			err = t.answer(ctx, req)
		}
		if err != nil && ctx.Err() == nil {
			t.Logger.WarnContext(ctx, "the relay is unreachable", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
		}
	}
}

var errRelayStatus = errors.New("the relay answered")

func (t *Tunnel) post(
	ctx context.Context, path string, body []byte,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(t.Base, "/")+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+t.Token)
	resp, err := t.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= http.StatusMultipleChoices {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%w %s", errRelayStatus, resp.Status)
	}
	return resp, nil
}

// poll returns the next relayed request, or nil when the hold ended.
func (t *Tunnel) poll(ctx context.Context) (*relay.Request, error) {
	resp, err := t.post(ctx, "/poll", nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNoContent {
		return nil, nil //nolint:nilnil // no request this round
	}
	var req relay.Request
	if err = json.NewDecoder(resp.Body).Decode(&req); err != nil {
		return nil, err
	}
	return &req, nil
}

func (t *Tunnel) answer(ctx context.Context, in *relay.Request) error {
	out := t.replay(ctx, in)
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	resp, err := t.post(ctx, "/respond/"+in.ID, body)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

func (t *Tunnel) replay(ctx context.Context, in *relay.Request) relay.Response {
	if !tunnelAllowed(in.Method, in.Path) {
		return relay.Response{
			Status: http.StatusForbidden, Header: nil, Body: []byte("forbidden\n"),
		}
	}
	req, err := http.NewRequestWithContext(ctx, in.Method, in.Path,
		io.LimitReader(bytes.NewReader(in.Body), maxTunnelBody))
	if err != nil {
		return relay.Response{
			Status: http.StatusBadRequest, Header: nil, Body: []byte("bad request\n"),
		}
	}
	req.Host = t.Host
	for k, v := range in.Header {
		req.Header[http.CanonicalHeaderKey(k)] = v
	}
	rec := httptest.NewRecorder()
	t.Handler.ServeHTTP(rec, req)
	return relay.Response{
		Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes(),
	}
}
