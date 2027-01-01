package gateway_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	"tools.xdoubleu.com/platform/api/access"
	platformmcp "tools.xdoubleu.com/platform/api/mcp"
	"tools.xdoubleu.com/platform/api/mcptools"
)

const (
	mcpHost = "mcp.xdoubleu.com"
	mcpURL  = "https://" + mcpHost
	program = "program"
	// Where the program wants people back; nothing listens there.
	programURL = "http://localhost:9/callback"
	identity   = "openid groups"
)

// startAppMCP stands in for one app on its own: its MCP endpoint wants its own
// gateway key, and other paths echo what the gateway sent.
func startAppMCP(t *testing.T, app, key string) string {
	t.Helper()
	server := platformmcp.NewServer(slog.New(slog.DiscardHandler), app)
	done := func(context.Context, mcptools.NoArgs) (proto.Message, error) {
		return &emptypb.Empty{}, nil
	}
	tools := mcptools.NewTools(server, access.Of(app)).Users()
	mcptools.AddReadTool(tools, app+"_see", "see", done)
	mcptools.AddWriteTool(tools, app+"_change", "change", done)
	if app == "food" {
		// Tools that mcp.xdoubleu.com must never show: the agent gate hides
		// whatever is not prefixed with an app the program holds.
		extra := mcptools.NewTools(server, access.Of("factory")).Users()
		mcptools.AddReadTool(extra, "factory_see", "see", done)
		mcptools.AddReadTool(extra, "get_alerts", "see", done)
	}
	mux := http.NewServeMux()
	mux.Handle("POST "+platformmcp.StandalonePath, platformmcp.GatewayAgentRoute(
		key, platformmcp.StreamableHandler(slog.New(slog.DiscardHandler), server)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Echo-Path", r.URL.Path)
		_ = json.NewEncoder(w).Encode(r.Header)
	})
	// The gateway's container has to reach it.
	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	web := httptest.NewUnstartedServer(mux)
	web.Listener.Close()
	web.Listener = listener
	web.Start()
	t.Cleanup(web.Close)
	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	return port
}

// addProgram lets a program ask people for what the gateway offers.
func (s *stack) addProgram(t *testing.T) {
	t.Helper()
	permissions := []object{}
	for _, scope := range mcpScopes() {
		permissions = append(permissions, object{"key": scope, "name": scope})
	}
	api, ok := s.admin(t, http.MethodPost, "apis",
		object{"name": "My apps", "resource": mcpURL})["id"].(string)
	require.True(t, ok)
	saved, ok := s.admin(t, http.MethodPut, "apis/"+api+"/permissions",
		object{"permissions": permissions})["permissions"].([]any)
	require.True(t, ok)
	ids := []any{}
	for _, permission := range saved {
		each, isObject := permission.(object)
		require.True(t, isObject)
		ids = append(ids, each["id"])
	}
	s.admin(t, http.MethodPost, "clients", object{
		"id": program, "name": "Program", "isPublic": true, "pkceEnabled": true,
		"callbackURLs": []string{programURL}, "accessTokenDurationMinutes": 1,
	})
	s.admin(t, http.MethodPut, "apis/"+api+"/clients/"+program, object{
		"userDelegatedAccess": true, "userDelegatedPermissionIds": ids,
	})
}

// mcpScopes is what the runtime stack's gateway.env tells the gateway to offer.
func mcpScopes() []string {
	scopes := []string{}
	for app, rights := range access.Programs() {
		for _, right := range rights {
			scopes = append(scopes, app+":"+right)
		}
	}
	return scopes
}

// allow signs person in to the program, where they leave only allowed ticked, and
// returns the program's token. Without a resource it is a token for signing in only.
func (s *stack) allow(t *testing.T, person, resource, allowed string) string {
	t.Helper()
	b := s.visitor(t, nil)
	s.signIn(t, b, person)
	b.client.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
		if r.URL.Host != pocketIDHost || r.URL.Path == "/interaction" {
			return http.ErrUseLastResponse
		}
		return nil
	}
	verifier := oauth2.GenerateVerifier()
	query := url.Values{
		"client_id": {program}, "response_type": {"code"}, "state": {random(t)},
		"redirect_uri": {programURL}, "code_challenge_method": {"S256"},
		"code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)},
		"scope":          {allowed},
		"prompt":         {"consent"},
	}
	if resource != "" {
		query.Set("resource", resource)
		query.Set("scope", identity+" "+strings.Join(mcpScopes(), " "))
	}
	asks := b.location(t, pocketIDURL+"/authorize?"+query.Encode())
	id := asks.Query().Get("interaction")
	require.NotEmpty(t, id, asks)
	next, ok := s.ask(t, b.client, http.MethodPost, "oidc/interactions/"+id+"/complete",
		object{"step": "consent", "scopes": strings.Fields(allowed)})["redirectUrl"].(string)
	require.True(t, ok)
	if strings.HasPrefix(next, "/") {
		next = pocketIDURL + next
	}
	code := b.location(t, next).Query().Get("code")
	require.NotEmpty(t, code)

	answer := b.post(t, pocketIDURL+"/api/oidc/token", url.Values{
		"grant_type": {"authorization_code"}, "client_id": {program}, "code": {code},
		"redirect_uri": {programURL}, "code_verifier": {verifier},
	})
	var token struct {
		Access string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal([]byte(answer.body), &token))
	require.NotEmpty(t, token.Access, answer.body)
	return token.Access
}

func (b *browser) location(t *testing.T, address string) *url.URL {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	require.NoError(t, err)
	res, err := b.client.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	to, err := res.Location()
	require.NoError(t, err, "%s: %d", address, res.StatusCode)
	return to
}

// asProgram sends requests to the MCP address with token.
type asProgram struct{ address, token string }

func (p asProgram) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Host, r.Host = p.address, mcpHost
	// Nobody can say who they are.
	r.Header.Set("X-User-Id", "someone")
	r.Header.Set("X-User-Groups", "food,books,todos")
	r.Header.Set("X-User-Scopes", "food:read food:write books:read")
	if p.token != "" {
		r.Header.Set("Authorization", "Bearer "+p.token)
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, ServerName: mcpHost,
	}}
	return transport.RoundTrip(r)
}

func (s *stack) status(t *testing.T, token string) (int, http.Header) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, mcpURL,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := asProgram{address: s.gateway, token: token}.RoundTrip(req)
	require.NoError(t, err)
	defer res.Body.Close()
	return res.StatusCode, res.Header
}

// usable tries every tool and returns the names of those listed and of those that
// worked.
func (s *stack) usable(t *testing.T, token string) ([]string, []string) {
	t.Helper()
	//nolint:exhaustruct // the defaults are fine
	client := mcp.NewClient(&mcp.Implementation{Name: "program", Version: "0"}, nil)
	//nolint:exhaustruct // the defaults are fine
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:   mcpURL,
		HTTPClient: &http.Client{Transport: asProgram{address: s.gateway, token: token}},
	}, nil)
	require.NoError(t, err)
	defer session.Close()
	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	listed, worked := []string{}, []string{}
	for _, tool := range tools.Tools {
		listed = append(listed, tool.Name)
	}
	for _, app := range []string{
		"books", "feeds", "food", "games", "learningpaths", "movies", "taste",
		"todos", "trains",
	} {
		for _, name := range []string{app + "_see", app + "_change"} {
			//nolint:exhaustruct // the defaults are fine
			res, callErr := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
			if callErr == nil && !res.IsError {
				worked = append(worked, name)
			}
		}
	}
	return listed, worked
}

//nolint:funlen // one end-to-end program token and tool access flow
func (s *stack) testPrograms(t *testing.T) {
	all := identity + " " + strings.Join(mcpScopes(), " ")
	resource := mcpURL
	full := s.allow(t, s.owner, resource, all)
	short := s.allow(t, s.member, resource, all)
	works, _ := s.status(t, short)
	require.Equal(t, http.StatusOK, works)

	t.Run("a program finds out where to sign in", func(t *testing.T) {
		status, header := s.status(t, "")
		assert.Equal(t, http.StatusUnauthorized, status)
		// One is what the gateway says, the other where a program looks by itself.
		usual := mcpURL + "/.well-known/oauth-protected-resource"
		_, said, _ := strings.Cut(header.Get("WWW-Authenticate"), `resource_metadata="`)
		said, _, _ = strings.Cut(said, `"`)
		for _, where := range []string{usual, said} {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, where, nil)
			require.NoError(t, err)
			res, err := asProgram{address: s.gateway, token: ""}.RoundTrip(req)
			require.NoError(t, err)
			defer res.Body.Close()
			var got struct {
				Resource string   `json:"resource"`
				Servers  []string `json:"authorization_servers"`
				Scopes   []string `json:"scopes_supported"`
			}
			body, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(body, &got), where)
			assert.Regexp(t, expected(t, "mcp"), strings.ReplaceAll(
				string(body), mcpURL, "https://mcp.xdoubleu.com"))
			assert.Equal(t, resource, got.Resource)
			assert.Equal(t, []string{pocketIDURL}, got.Servers)
			assert.ElementsMatch(t, strings.Fields(all), got.Scopes)
		}
	})
	t.Run("only what the person has and allowed", func(t *testing.T) {
		listed, worked := s.usable(t, full)
		assert.ElementsMatch(t, []string{"food_see", "food_change"}, listed)
		assert.Equal(t, []string{"food_see", "food_change"}, worked)
		assert.NotContains(t, listed, "factory_see")
		assert.NotContains(t, listed, "get_alerts")

		_, worked = s.usable(t, s.allow(t, s.owner, resource,
			identity+" food:read"))
		assert.Equal(t, []string{"food_see"}, worked)

		_, worked = s.usable(t, s.allow(t, s.owner, resource, identity+" food:write"))
		assert.Empty(t, worked)

		_, worked = s.usable(t, s.allow(t, s.member, resource, all))
		assert.Empty(t, worked)

		// A person in the app's group needs no legacy account link.
		listed, worked = s.usable(t, s.allow(t, s.stranger, resource,
			identity+" food:read"))
		assert.ElementsMatch(t, []string{"food_see", "food_change"}, listed)
		assert.Equal(t, []string{"food_see"}, worked)

		// Several apps' tools come from their own targets.
		s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
			object{"userIds": []string{s.owner, s.allApps}})
		listed, worked = s.usable(t, s.allow(t, s.owner, resource,
			identity+" food:read food:write books:read"))
		s.admin(t, http.MethodPut, "user-groups/"+s.books+"/users",
			object{"userIds": []string{s.allApps}})
		assert.ElementsMatch(t, []string{
			"food_see", "food_change", "books_see", "books_change",
		}, listed)
		assert.ElementsMatch(t, []string{"food_see", "food_change", "books_see"}, worked)

		// Every app's target works with its own key, and its tools carry the
		// app's name. Changing needs a write scope only where the app offers it.
		listed, worked = s.usable(t, s.allow(t, s.allApps, resource, all))
		allListed := []string{}
		allWorked := []string{}
		for app, rights := range access.Programs() {
			allListed = append(allListed, app+"_see", app+"_change")
			allWorked = append(allWorked, app+"_see")
			if slices.Contains(rights, "write") {
				allWorked = append(allWorked, app+"_change")
			}
		}
		assert.ElementsMatch(t, allListed, listed)
		assert.ElementsMatch(t, allWorked, worked)
	})
	t.Run("only a token for this address, of a person with groups", func(t *testing.T) {
		for name, token := range map[string]string{
			"made up":        "x.y.z",
			"changed":        full[:len(full)-8] + "AAAAAAAA",
			"for signing in": s.allow(t, s.owner, "", identity),
			"without groups": s.allow(t, s.owner, resource, "openid food:read"),
		} {
			status, _ := s.status(t, token)
			assert.Contains(t, []int{
				http.StatusUnauthorized, http.StatusForbidden,
			}, status, name)
		}
	})
	t.Run("leaving the group", func(t *testing.T) {
		token := s.allow(t, s.owner, resource, all)
		_, worked := s.usable(t, token)
		require.NotEmpty(t, worked)
		s.admin(t, http.MethodPut, "user-groups/"+s.food+"/users",
			object{"userIds": []string{}})
		require.Eventually(t, func() bool {
			_, worked = s.usable(t, token)
			return len(worked) == 0
		}, soon, every)
	})
	t.Run("withdrawing what the program was allowed", func(t *testing.T) {
		token := s.allow(t, s.owner, resource, all)
		status, _ := s.status(t, token)
		require.Equal(t, http.StatusOK, status)
		b := s.visitor(t, nil)
		s.signIn(t, b, s.owner)
		s.ask(t, b.client, http.MethodDelete, "users/me/authorized-clients/"+program, nil)
		require.Eventually(t, func() bool {
			status, _ = s.status(t, token)
			return status == http.StatusUnauthorized
		}, soon, every)
	})
	t.Run("a token stops when it expires", func(t *testing.T) {
		require.Eventually(t, func() bool {
			status, _ := s.status(t, short)
			return status == http.StatusUnauthorized
		}, 6*soon, every)
	})
}
