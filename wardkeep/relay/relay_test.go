package relay_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardkeep/relay"
)

func newServer(t *testing.T) (*relay.Relay, *httptest.Server) {
	t.Helper()
	r := relay.New("/api/relay/board")
	mux := http.NewServeMux()
	r.Mount(mux, "/relay", func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			if req.Header.Get("X-Owner") == "" {
				http.Error(w, "login", http.StatusUnauthorized)
				return
			}
			next(w, req)
		}
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return r, ts
}

func do(
	t *testing.T, method, url string, body any, header map[string]string,
) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req, err := http.NewRequestWithContext(t.Context(), method, url, &buf)
	require.NoError(t, err)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func pair(t *testing.T, r *relay.Relay, ts *httptest.Server) string {
	t.Helper()
	resp := do(t, http.MethodPost, ts.URL+"/relay/pair",
		relay.PairRequest{Code: strings.ToLower(r.NewCode())}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var out relay.PairResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	assert.True(t, strings.HasPrefix(out.Token, relay.TokenPrefix))
	return out.Token
}

func TestCodeIsSingleUseAndOwnerOnly(t *testing.T) {
	r, ts := newServer(t)

	resp := do(t, http.MethodPost, ts.URL+"/relay/code", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	resp = do(t, http.MethodPost, ts.URL+"/relay/code", nil,
		map[string]string{"X-Owner": "1"})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var code relay.CodeResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&code))

	resp = do(t, http.MethodPost, ts.URL+"/relay/pair",
		relay.PairRequest(code), nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp = do(t, http.MethodPost, ts.URL+"/relay/pair",
		relay.PairRequest(code), nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	resp = do(t, http.MethodPost, ts.URL+"/relay/pair", "not an object", nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.True(t, r.Status().Paired)
}

func TestDeviceRoutesNeedTheToken(t *testing.T) {
	r, ts := newServer(t)
	for _, path := range []string{"/relay/poll", "/relay/respond/x"} {
		resp := do(t, http.MethodPost, ts.URL+path, nil, nil)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, path)
		resp = do(t, http.MethodPost, ts.URL+path, nil,
			map[string]string{"Authorization": "Bearer wkt_guess"})
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, path)
	}
	token := pair(t, r, ts)
	r.Revoke()
	resp := do(t, http.MethodPost, ts.URL+"/relay/poll", nil,
		map[string]string{"Authorization": "Bearer " + token})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.False(t, r.Status().Paired)
}

func TestBoardIsOfflineUntilPaired(t *testing.T) {
	_, ts := newServer(t)
	resp := do(t, http.MethodGet, ts.URL+"/relay/board/", nil,
		map[string]string{"X-Owner": "1"})
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	resp = do(t, http.MethodGet, ts.URL+"/relay/board/", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

// answer plays the local app for one request. It ends before the test does,
// as the subtest waits on the request it reports.
func answer(
	t *testing.T, ts *httptest.Server, token string, out relay.Response,
) <-chan relay.Request {
	t.Helper()
	got := make(chan relay.Request, 1)
	finished := make(chan struct{})
	t.Cleanup(func() { <-finished })
	send := func(path string, body any) *http.Response {
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(body)
		req, err := http.NewRequestWithContext(
			context.Background(), http.MethodPost, ts.URL+path, &buf)
		if err != nil {
			return nil
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil
		}
		return resp
	}
	go func() {
		defer close(finished)
		resp := send("/relay/poll", nil)
		if resp == nil {
			return
		}
		defer func() { _ = resp.Body.Close() }()
		var req relay.Request
		if json.NewDecoder(resp.Body).Decode(&req) != nil {
			return
		}
		got <- req
		if done := send("/relay/respond/"+req.ID, out); done != nil {
			_ = done.Body.Close()
		}
	}()
	return got
}

func TestBoardForwardsAndKeepsTheHumanMarkOffTheServer(t *testing.T) {
	r, ts := newServer(t)
	token := pair(t, r, ts)

	cases := []struct {
		name   string
		header map[string]string
		site   string
	}{
		{"browser", map[string]string{"Sec-Fetch-Site": "same-origin"}, "same-origin"},
		{"script", map[string]string{}, "cross-site"},
		{"cross-site page", map[string]string{"Sec-Fetch-Site": "cross-site"}, "cross-site"},
		{
			"agent bearer",
			map[string]string{"Sec-Fetch-Site": "same-origin", "Authorization": "Bearer a"},
			"cross-site",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := answer(t, ts, token, relay.Response{
				Status: http.StatusCreated,
				Header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"x=1"}},
				Body:   []byte(`{"ok":true}`),
			})
			header := map[string]string{"X-Owner": "1", "Cookie": "session=secret"}
			for k, v := range c.header {
				header[k] = v
			}
			url := ts.URL + "/relay/board/factory.v1.TaskService/MoveTask?a=1"
			resp := do(t, http.MethodPost, url, map[string]string{"id": "T-1"}, header)
			body, _ := io.ReadAll(resp.Body)

			assert.Equal(t, http.StatusCreated, resp.StatusCode)
			assert.JSONEq(t, `{"ok":true}`, string(body))
			assert.Empty(t, resp.Header.Get("Set-Cookie"))
			req := <-got
			assert.Equal(t, "/factory.v1.TaskService/MoveTask?a=1", req.Path)
			assert.Equal(t, http.MethodPost, req.Method)
			assert.Equal(t, c.site, req.Header.Get("Sec-Fetch-Site"))
			assert.Empty(t, req.Header.Get("Cookie"))
			assert.Empty(t, req.Header.Get("Authorization"))
		})
	}
}

func TestBoardRewritesLinksToThePrefix(t *testing.T) {
	r, ts := newServer(t)
	token := pair(t, r, ts)
	owner := map[string]string{"X-Owner": "1"}

	answer(t, ts, token, relay.Response{
		Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/html"}},
		Body: []byte(`<script src="/env.js"></script>`),
	})
	resp := do(t, http.MethodGet, ts.URL+"/relay/board/", nil, owner)
	body, _ := io.ReadAll(resp.Body)
	assert.Equal(t, `<script src="/api/relay/board/env.js"></script>`, string(body))

	answer(t, ts, token, relay.Response{
		Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/javascript"}},
		Body: []byte(`window.__ENV__={API_URL:"",X:1};`),
	})
	resp = do(t, http.MethodGet, ts.URL+"/relay/board/env.js", nil, owner)
	body, _ = io.ReadAll(resp.Body)
	assert.Equal(t, `window.__ENV__={API_URL:"/api/relay/board",X:1};`, string(body))
}

func TestStatusAndTooLarge(t *testing.T) {
	r, ts := newServer(t)
	owner := map[string]string{"X-Owner": "1"}
	resp := do(t, http.MethodGet, ts.URL+"/relay/status", nil, owner)
	var st relay.Status
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&st))
	assert.Equal(t, relay.Status{Paired: false, Online: false}, st)

	pair(t, r, ts)
	resp = do(t, http.MethodGet, ts.URL+"/relay/status", nil, owner)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&st))
	assert.Equal(t, relay.Status{Paired: true, Online: true}, st)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		ts.URL+"/relay/board/x", bytes.NewReader(make([]byte, 2<<20)))
	require.NoError(t, err)
	req.Header.Set("X-Owner", "1")
	big, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = big.Body.Close()
	assert.Equal(t, http.StatusRequestEntityTooLarge, big.StatusCode)

	resp = do(t, http.MethodDelete, ts.URL+"/relay/pairing", nil, owner)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.False(t, r.Status().Paired)
}

func TestUnansweredRequestTimesOut(t *testing.T) {
	r := relay.New("/b")
	relay.SetTimeouts(r, time.Hour, 50*time.Millisecond)
	mux := http.NewServeMux()
	r.Mount(mux, "/relay", func(next http.HandlerFunc) http.HandlerFunc { return next })
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	pair(t, r, ts)

	resp := do(t, http.MethodGet, ts.URL+"/relay/board/x", nil, nil)
	assert.Equal(t, http.StatusGatewayTimeout, resp.StatusCode)
}

func TestPollEndsEmptyAndRespondUnknown(t *testing.T) {
	r := relay.New("/b")
	relay.SetTimeouts(r, 20*time.Millisecond, time.Second)
	mux := http.NewServeMux()
	r.Mount(mux, "/relay", func(next http.HandlerFunc) http.HandlerFunc { return next })
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	token := pair(t, r, ts)
	auth := map[string]string{"Authorization": "Bearer " + token}

	resp := do(t, http.MethodPost, ts.URL+"/relay/poll", nil, auth)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp = do(t, http.MethodPost, ts.URL+"/relay/respond/nope",
		relay.Response{Status: 200, Header: nil, Body: nil}, auth)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp = do(t, http.MethodPost, ts.URL+"/relay/respond/nope", "x", auth)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}
