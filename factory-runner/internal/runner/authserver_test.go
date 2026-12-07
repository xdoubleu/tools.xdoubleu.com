package runner_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/factory-runner/internal/runner"
)

// authServer is a stand-in OAuth server: metadata, then client_credentials tokens.
type authServer struct {
	srv       *httptest.Server
	discovers int
	mints     int
	expiresIn int
	status    int
	token     string
	user      string
	pass      string
}

func newAuthServer(t *testing.T) *authServer {
	t.Helper()
	a := &authServer{
		srv: nil, discovers: 0, mints: 0, expiresIn: 3600, status: http.StatusOK,
		token: "tok-1", user: "", pass: "",
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server",
		func(w http.ResponseWriter, _ *http.Request) {
			a.discovers++
			_ = json.NewEncoder(w).Encode(map[string]string{
				"token_endpoint": a.srv.URL + "/token",
			})
		})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		a.mints++
		a.user, a.pass, _ = r.BasicAuth()
		assert.Equal(t, "client_credentials", r.FormValue("grant_type"))
		if a.status != http.StatusOK {
			http.Error(w, "client-secret-leak-attempt", a.status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": a.token, "expires_in": a.expiresIn,
		})
	})
	a.srv = httptest.NewServer(mux)
	t.Cleanup(a.srv.Close)
	return a
}

func (a *authServer) source(now func() time.Time) *runner.MCPTokenSource {
	return &runner.MCPTokenSource{
		ServerURL: a.srv.URL, ClientID: "agent-1", ClientSecret: "s3cret",
		HTTP: nil, Now: now,
	}
}
