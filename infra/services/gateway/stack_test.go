package gateway_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	pocketIDHost = "pocket-id.test:1411"
	pocketIDURL  = "http://" + pocketIDHost
	// Without https Pocket ID only accepts a way back to localhost.
	gatewayHost = "polls.localhost:80"
	pollsURL    = "http://polls.localhost"

	postgresImage = "postgres:17"
	startTimeout  = 40 * time.Second
)

// stack is everything in containers, on a network of its own.
type stack struct {
	id, adminKey, sessionKey, pollsKey string
	// Where this computer reaches each of them.
	pocketID, gateway, secondStep, app, proxy string
	// People: owner and member are in the group for Polls, outsider isn't.
	owner, member, outsider, group string
	// The owner is in the group for food; the stranger has no user of ours.
	food, books, stranger string
	// The watcher has Movies, and with it Family; the manager has Connections.
	watcher, movies, manager string
	// How Polls is started.
	pollsOptions []string
}

func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
	require.NoError(t, err, "docker %s: %s", args[0], out)
	return strings.TrimSpace(string(out))
}

func (s *stack) name(container string) string { return s.id + "-" + container }

// run starts a container; options come before its image.
func (s *stack) run(t *testing.T, name, image string, options ...string) {
	t.Helper()
	args := append([]string{
		"run", "-d", "--name", s.name(name), "--network", s.id, "--network-alias", name,
	}, options...)
	docker(t, append(args, image)...)
}

func (s *stack) port(t *testing.T, container, port string) string {
	t.Helper()
	first, _, _ := strings.Cut(docker(t, "port", s.name(container), port), "\n")
	return first
}

//nolint:funlen // starts the whole gateway stack in order
func startStack(t *testing.T) *stack {
	t.Helper()
	id := "gateway-test-" + random(t)[:8]
	s := &stack{ //nolint:exhaustruct // filled in below
		id: id, adminKey: random(t), sessionKey: random(t),
	}
	root, err := filepath.Abs("../../..")
	require.NoError(t, err)
	docker(t, "build", "-q", "-t", id+"-gateway", root+"/infra/services/gateway")
	docker(t, "build", "-q", "-t", id+"-pocket-id", root+"/infra/services/pocket-id")
	docker(t, "build", "-q", "-t", id+"-pocket-id-proxy", "--file",
		root+"/infra/services/pocket-id-proxy/Dockerfile", root)
	docker(t, "build", "-q", "-t", id+"-polls", "--target", "app",
		"--build-arg", "APP=polls", "-f", root+"/platform/web/Dockerfile", root)
	docker(t, "network", "create", id)
	t.Cleanup(func() { s.remove(t) })

	s.run(t, "postgres", postgresImage, "-e", "POSTGRES_PASSWORD=test")
	require.Eventually(t, func() bool {
		// Over TCP: while it sets itself up it only has the socket.
		return exec.CommandContext(t.Context(), "docker", "exec", s.name("postgres"),
			"pg_isready", "-q", "-h", "127.0.0.1").Run() == nil
	}, startTimeout, every)
	for _, database := range []string{"pocket_id", "polls"} {
		docker(t, "exec", s.name("postgres"), "psql", "-qU", "postgres",
			"-c", "create database "+database)
	}
	dsn := "postgres://postgres:test@postgres:5432/"
	s.run(t, "pocket-id", id+"-pocket-id", "--network-alias", "pocket-id.test",
		"-p", "127.0.0.1::1411", "-e", "APP_URL="+pocketIDURL,
		"-e", "ENCRYPTION_KEY="+random(t), "-e", "STATIC_API_KEY="+s.adminKey,
		"-e", "DB_CONNECTION_STRING="+dsn+"pocket_id", "-e", "ANALYTICS_DISABLED=true",
		"-e", "DISABLE_RATE_LIMITING=true")
	s.pocketID = s.port(t, "pocket-id", "1411")
	s.healthy(t, s.pocketID)

	secret, gatewaySecret := s.fillPocketID(t)
	proxyHost := "pocket-id-proxy.test:8080"
	s.run(t, "pocket-id-proxy", id+"-pocket-id-proxy",
		"--network-alias", "pocket-id-proxy.test", "-p", "127.0.0.1::8080",
		"-e", "POCKET_ID_ADDRESS="+pocketIDURL,
		"-e", "POCKET_ID_URL="+pocketIDURL,
		"-e", "POCKET_ID_CLIENT_SECRET="+gatewaySecret)
	s.proxy = s.port(t, "pocket-id-proxy", "8080")
	s.healthy(t, s.proxy)
	echo := "host.docker.internal:" + startEcho(t)
	gatewayKey := random(t)
	s.pollsKey = gatewayKey
	s.pollsOptions = []string{
		"-p", "127.0.0.1::8000", "-e", "ENV=test",
		"-e", "DB_DSN=" + dsn + "polls", "-e", "GATEWAY_KEY=" + gatewayKey,
	}
	s.run(t, "polls", id+"-polls", s.pollsOptions...)
	s.app = s.port(t, "polls", "8000")
	mcpKey := random(t)
	s.run(t, "gateway", id+"-gateway",
		"--add-host", "host.docker.internal:host-gateway",
		"-e", "MCP_URL="+mcpURL, "-e", "MCP_HOST="+mcpHost,
		"-e", "MCP_ADDRESS=host.docker.internal:"+s.startTools(t, mcpKey),
		"-e", "MCP_SCOPES="+strings.Join(mcpScopes(), `", "`),
		"-e", "MCP_GATEWAY_KEY="+mcpKey,
		"-p", "127.0.0.1::3000", "-p", "127.0.0.1::3001",
		"-e", "OIDC_COOKIE_SECRET="+s.sessionKey,
		"-e", "POCKET_ID_URL="+pocketIDURL, "-e", "POCKET_ID_ADDRESS="+pocketIDHost,
		"-e", "POCKET_ID_PROXY_ADDRESS="+proxyHost,
		"-e", "POLLS_URL="+pollsURL, "-e", "POLLS_HOST=polls.localhost",
		"-e", "POLLS_ADDRESS=polls:8000",
		"-e", "POLLS_CLIENT_SECRET="+secret, "-e", "POLLS_GATEWAY_KEY="+gatewayKey,
		// Not started here: only who gets past the gateway.
		"-e", "TRAINS_URL=http://trains.localhost", "-e", "TRAINS_HOST=trains.localhost",
		"-e", "TRAINS_ADDRESS=trains:8000", "-e", "TRAINS_CLIENT_SECRET="+secret,
		"-e", "TRAINS_GATEWAY_KEY="+random(t),
		"-e", "TODOS_URL=http://todos.localhost", "-e", "TODOS_HOST=todos.localhost",
		"-e", "TODOS_ADDRESS=todos:8000", "-e", "TODOS_CLIENT_SECRET="+secret,
		"-e", "TODOS_GATEWAY_KEY="+random(t),
		"-e", "GAMES_URL=http://games.localhost", "-e", "GAMES_HOST=games.localhost",
		"-e", "GAMES_ADDRESS=games:8000", "-e", "GAMES_CLIENT_SECRET="+secret,
		"-e", "GAMES_GATEWAY_KEY="+random(t),
		"-e", "MOVIES_URL=http://movies.localhost", "-e", "MOVIES_HOST=movies.localhost",
		"-e", "MOVIES_ADDRESS=movies:8000", "-e", "MOVIES_CLIENT_SECRET="+secret,
		"-e", "MOVIES_GATEWAY_KEY="+random(t),
		"-e", "FOOD_URL=http://food.localhost", "-e", "FOOD_HOST=food.localhost",
		"-e", "FOOD_ADDRESS="+echo, "-e", "FOOD_CLIENT_SECRET="+secret,
		"-e", "FOOD_GATEWAY_KEY="+random(t),
		"-e", "FEEDS_URL=http://feeds.localhost", "-e", "FEEDS_HOST=feeds.localhost",
		"-e", "FEEDS_ADDRESS=feeds:8000", "-e", "FEEDS_CLIENT_SECRET="+secret,
		"-e", "FEEDS_GATEWAY_KEY="+random(t),
		"-e", "BOOKS_URL="+booksURL, "-e", "BOOKS_HOST=books.localhost",
		"-e", "BOOKS_ADDRESS="+echo, "-e", "BOOKS_CLIENT_SECRET="+secret,
		"-e", "ALERTS_URL=http://alerts.localhost", "-e", "ALERTS_HOST=alerts.localhost",
		"-e", "ALERTS_ADDRESS="+echo, "-e", "ALERTS_CLIENT_SECRET="+secret,
		"-e", "ALERTS_GATEWAY_KEY="+random(t),
		"-e", "BOOKS_GATEWAY_KEY="+random(t),
		"-e", "LEARNINGPATHS_URL=http://learningpaths.localhost",
		"-e", "LEARNINGPATHS_HOST=learningpaths.localhost",
		"-e", "LEARNINGPATHS_ADDRESS="+echo,
		"-e", "LEARNINGPATHS_CLIENT_SECRET="+secret,
		"-e", "LEARNINGPATHS_GATEWAY_KEY="+random(t),
		"-e", "TASTE_URL=http://taste.localhost", "-e", "TASTE_HOST=taste.localhost",
		"-e", "TASTE_ADDRESS="+echo, "-e", "TASTE_CLIENT_SECRET="+secret,
		"-e", "TASTE_GATEWAY_KEY="+random(t),
		"-e", "FAMILY_URL="+familyURL, "-e", "FAMILY_HOST=family.localhost",
		"-e", "FAMILY_ADDRESS="+echo, "-e", "FAMILY_GATEWAY_KEY="+random(t),
		"-e", "FAMILY_CLIENT_SECRET="+s.addApp(t, "family", s.movies),
		"-e", "CONNECTIONS_URL="+connectionsURL,
		"-e", "CONNECTIONS_HOST=connections.localhost",
		"-e", "CONNECTIONS_ADDRESS="+echo, "-e", "CONNECTIONS_GATEWAY_KEY="+random(t),
		// Pocket ID lets everyone in here, to see that the gateway doesn't.
		"-e", "CONNECTIONS_CLIENT_SECRET="+s.addApp(t, "connections"))
	s.gateway = s.port(t, "gateway", "3000")
	s.secondStep = s.port(t, "gateway", "3001")
	s.healthy(t, s.app)
	s.healthy(t, s.gateway)
	return s
}

// deployPolls replaces Polls as Kamal does: the new one starts next to the old one,
// which then goes.
func (s *stack) deployPolls(t *testing.T) {
	t.Helper()
	s.run(t, "polls-next", s.name("polls"),
		append([]string{"--network-alias", "polls"}, s.pollsOptions...)...)
	s.app = s.port(t, "polls-next", "8000")
	s.healthy(t, s.app)
	docker(t, "stop", s.name("polls"))
}

// remove prints what the containers said when a test failed, and cleans up.
func (s *stack) remove(t *testing.T) {
	for _, name := range []string{
		"gateway", "polls-next", "polls", "pocket-id-proxy", "pocket-id", "postgres",
	} {
		if t.Failed() {
			out, _ := exec.Command(
				"docker", "logs", "--tail", "40", s.name(name)).CombinedOutput()
			t.Logf("%s:\n%s", name, out)
		}

		_ = exec.Command("docker", "rm", "-fv", s.name(name)).Run()

		_ = exec.Command("docker", "rmi", s.name(name)).Run()
	}

	_ = exec.Command("docker", "network", "rm", s.id).Run()
}

func (s *stack) healthy(t *testing.T, address string) {
	t.Helper()
	require.Eventually(t, func() bool {
		conn, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			return false
		}
		_ = conn.Close()
		req, err := http.NewRequestWithContext(
			t.Context(), http.MethodGet, "http://"+address+"/healthz", nil)
		require.NoError(t, err)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode < http.StatusMultipleChoices
	}, startTimeout, every, address)
}

type object = map[string]any

// admin changes something in Pocket ID.
func (s *stack) admin(t *testing.T, method, path string, body any) object {
	t.Helper()
	return s.ask(t, http.DefaultClient, method, "admin/"+path, body)
}

// sessions lists the Pocket ID sessions of a person.
func (s *stack) sessions(t *testing.T, user string) []string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"http://"+s.pocketID+"/api/admin/users/"+user+"/sessions", nil)
	require.NoError(t, err)
	req.Header.Set("X-Api-Key", s.adminKey)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Less(t, res.StatusCode, http.StatusMultipleChoices, "sessions: %s", raw)
	var got []struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(raw, &got))
	ids := make([]string, 0, len(got))
	for _, session := range got {
		ids = append(ids, session.ID)
	}
	return ids
}

func (s *stack) ask(
	t *testing.T, client *http.Client, method, path string, body any,
) object {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), method,
		"http://"+s.pocketID+"/api/"+path, bytes.NewReader(raw))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if client == http.DefaultClient {
		req.Header.Set("X-Api-Key", s.adminKey)
	} else {
		req.URL.Host, req.Host = pocketIDHost, pocketIDHost
	}
	res, err := client.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	raw, err = io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Less(t, res.StatusCode, http.StatusMultipleChoices,
		"%s %s: %s", method, path, raw)
	out := object{}
	if len(raw) > 0 && raw[0] == '{' {
		require.NoError(t, json.Unmarshal(raw, &out))
	}
	return out
}

// fillPocketID adds the people, their group and the entry for Polls. It returns
// the entry's secret and the sidecar's client secret, which can only read users.
func (s *stack) fillPocketID(t *testing.T) (string, string) {
	t.Helper()
	text := func(o object, key string) string {
		value, ok := o[key].(string)
		require.True(t, ok, "%s in %v", key, o)
		return value
	}
	s.group = text(s.admin(t, http.MethodPost, "user-groups",
		object{"name": "polls", "friendlyName": "Polls"}), "id")
	person := func(name string, groups ...string) string {
		return text(s.admin(t, http.MethodPost, "users", object{
			"username": name, "firstName": name, "displayName": name,
			"email": name + "@example.com", "emailVerified": true,
			"isAdmin": name == "owner", "userGroupIds": groups,
		}), "id")
	}
	group := func(name string) string {
		return text(s.admin(t, http.MethodPost, "user-groups",
			object{"name": name, "friendlyName": name}), "id")
	}
	s.food = group("food")
	s.books = group("books")
	s.owner = person("owner", s.group, s.food, group("factory"))
	s.member, s.outsider = person("member", s.group), person("outsider")
	s.stranger = person("stranger", s.food)
	s.movies = group("movies")
	s.watcher = person("watcher", s.movies)
	s.manager = person("manager", group("factory_admin"))
	s.addProgram(t)
	s.admin(t, http.MethodPost, "clients", object{
		"id": "calendar", "name": "Food calendar", "isPublic": true, "pkceEnabled": true,
		"skipConsent": true, "accessTokenDurationMinutes": 525600,
		"callbackURLs": []string{foodURL + "/calendar/callback"},
	})
	s.admin(t, http.MethodPost, "clients", object{
		"id": "kobo", "name": "Kobo", "isPublic": true, "pkceEnabled": true,
		"skipConsent": true, "accessTokenDurationMinutes": 525600,
		"callbackURLs": []string{booksURL + "/kobo/callback"},
	})
	s.admin(t, http.MethodPost, "clients", object{
		"id": "polls", "name": "Polls", "isPublic": false, "pkceEnabled": true,
		"skipConsent": true, "isGroupRestricted": true,
		"callbackURLs": []string{pollsURL + "/oauth/callback"},
	})
	s.admin(t, http.MethodPut, "user-groups/"+s.group+"/allowed-clients",
		object{"clientIds": []string{"polls"}})
	secret := text(s.admin(
		t, http.MethodPost, "clients/polls/secrets", object{},
	), "secret")

	readID := s.usersReadPermission(t)
	s.admin(t, http.MethodPost, "clients", object{
		"id": "gateway-api", "name": "Gateway API", "isPublic": false,
		"pkceEnabled": false, "callbackURLs": []string{},
	})
	gatewaySecret := text(s.admin(
		t, http.MethodPost, "clients/gateway-api/secrets", object{},
	), "secret")
	s.admin(t, http.MethodPut,
		"apis/00000000-0000-0000-0000-000000000000/clients/gateway-api", object{
			"userDelegatedAccess": false, "clientAccess": true,
			"userDelegatedPermissionIds": []string{},
			"clientPermissionIds":        []string{readID},
		})
	return secret, gatewaySecret
}

// usersReadPermission returns the id of users:read on Pocket ID's built-in API.
func (s *stack) usersReadPermission(t *testing.T) string {
	t.Helper()
	apis, ok := s.admin(t, http.MethodGet, "apis", nil)["data"].([]any)
	require.True(t, ok, "apis")
	for _, raw := range apis {
		api, isObject := raw.(object)
		require.True(t, isObject)
		if api["id"] != "00000000-0000-0000-0000-000000000000" {
			continue
		}
		permissions, isList := api["permissions"].([]any)
		require.True(t, isList)
		for _, rawPermission := range permissions {
			permission, isPermissionObject := rawPermission.(object)
			require.True(t, isPermissionObject)
			if permission["key"] == "users:read" {
				id, isString := permission["id"].(string)
				require.True(t, isString)
				return id
			}
		}
	}
	t.Fatal("users:read permission not found")
	return ""
}
