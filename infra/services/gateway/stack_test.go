package gateway_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/access"
)

const (
	pocketIDHost    = "pocket-id.test:1411"
	pocketIDURL     = "http://" + pocketIDHost
	gatewayHost     = "polls.xdoubleu.com:443"
	secondStepHost  = "polls.xdoubleu.com:80"
	pollsHTTPURL    = "http://polls.xdoubleu.com"
	pollsURL        = "https://polls.xdoubleu.com"
	kamalProxyImage = "basecamp/kamal-proxy:v0.10.5"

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
	// The owner is in the group for food; the stranger is in it too.
	food, books, stranger string
	// The watcher has Movies, and with it Family; the manager has Connections.
	watcher, movies, manager string
	// allApps is in every app with MCP tools, and appGroups are those groups.
	allApps   string
	appGroups map[string]string
	// Where this computer reaches each app's MCP server, and the key it wants.
	appKeys, appAddresses map[string]string
	// How Polls is started.
	pollsOptions []string
	certPool     *x509.CertPool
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

// testCertificate makes a throwaway certificate for the gateway's public hosts.
func testCertificate(t *testing.T) (string, string, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "gateway.test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"*.xdoubleu.com", "localhost"},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(
		rand.Reader, &template, &template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return certPEM, keyPEM, pool
}

// proxyDeploy registers a service on the internal kamal-proxy, as Kamal does.
func (s *stack) proxyDeploy(t *testing.T, service, host, target, healthPath string) {
	t.Helper()
	docker(t, "exec", s.name("kamal-proxy"), "kamal-proxy", "deploy", service,
		"--target", target, "--host", host, "--health-check-path", healthPath,
		"--forward-headers=true", "--deploy-timeout=10s", "--drain-timeout=2s")
}

//nolint:funlen // the stack setup reads as one list
func startStack(t *testing.T) *stack {
	t.Helper()
	id := "gateway-test-" + random(t)[:8]
	certPEM, keyPEM, pool := testCertificate(t)
	s := &stack{ //nolint:exhaustruct // filled in below
		id: id, adminKey: random(t), sessionKey: random(t), certPool: pool,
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
	mcpApps := []string{
		"books", "feeds", "food", "games", "learningpaths", "movies", "taste",
		"todos", "trains",
	}
	s.appKeys, s.appAddresses = map[string]string{}, map[string]string{}
	for _, app := range mcpApps {
		key := random(t)
		s.appKeys[app] = key
		s.appAddresses[app] = "host.docker.internal:" + startAppMCP(t, app, key)
	}
	appEnv := func(app string) []string {
		return []string{
			"-e", strings.ToUpper(app) + "_ADDRESS=" + s.appAddresses[app],
			"-e", strings.ToUpper(app) + "_GATEWAY_KEY=" + s.appKeys[app],
		}
	}
	gatewayKey := random(t)
	s.pollsKey = gatewayKey
	s.pollsOptions = []string{
		"-p", "127.0.0.1::8000", "-e", "ENV=test",
		"-e", "DB_DSN=" + dsn + "polls", "-e", "GATEWAY_KEY=" + gatewayKey,
	}
	s.run(t, "polls", id+"-polls", s.pollsOptions...)
	s.app = s.port(t, "polls", "8000")
	s.run(t, "kamal-proxy", kamalProxyImage,
		"--add-host", "host.docker.internal:host-gateway")
	require.Eventually(t, func() bool {
		return exec.CommandContext(t.Context(), "docker", "exec", s.name("kamal-proxy"),
			"kamal-proxy", "list").Run() == nil
	}, startTimeout, 100*time.Millisecond, "kamal-proxy ready")
	s.proxyDeploy(t, "polls", "polls.xdoubleu.com", "polls:8000", "/healthz")
	for _, app := range []string{"alerts", "family", "connections"} {
		s.proxyDeploy(t, "app-"+app, app+".xdoubleu.com", echo, "/healthz")
	}
	for _, app := range mcpApps {
		s.proxyDeploy(t, "app-"+app, app+".xdoubleu.com", s.appAddresses[app], "/")
	}
	passThrough := []string{"id.xdoubleu.com", "ai.xdoubleu.com", "tools.xdoubleu.com"}
	for _, host := range passThrough {
		s.proxyDeploy(t, "pass-"+strings.Split(host, ".")[0], host, echo, "/healthz")
	}
	gatewayOptions := []string{
		"--add-host", "host.docker.internal:host-gateway",
		"-e", "ORIGIN_CERT_PEM=" + strings.ReplaceAll(certPEM, "\n", `\n`),
		"-e", "ORIGIN_KEY_PEM=" + strings.ReplaceAll(keyPEM, "\n", `\n`),
		"-e", "MCP_URL=" + mcpURL, "-e", "MCP_HOST=" + mcpHost,
		"-e", "MCP_SCOPES=" + strings.Join(mcpScopes(), `", "`),
		"-p", "127.0.0.1::443", "-p", "127.0.0.1::3001",
		"-e", "OIDC_COOKIE_SECRET=" + s.sessionKey,
		"-e", "POCKET_ID_URL=" + pocketIDURL, "-e", "POCKET_ID_ADDRESS=" + pocketIDHost,
		"-e", "POCKET_ID_HOST=id.xdoubleu.com",
		"-e", "OPEN_WEBUI_HOST=ai.xdoubleu.com", "-e", "LEGACY_TOOLS_HOST=tools.xdoubleu.com",
		"-e", "KAMAL_PROXY_ADDRESS=kamal-proxy:80",
		"-e", "POCKET_ID_PROXY_ADDRESS=" + proxyHost,
		"-e", "POLLS_URL=" + pollsURL, "-e", "POLLS_HOST=polls.xdoubleu.com",
		"-e", "POLLS_CLIENT_SECRET=" + secret,
		"-e", "POLLS_GATEWAY_KEY=" + gatewayKey,
		"-e", "TRAINS_URL=https://trains.xdoubleu.com",
		"-e", "TRAINS_HOST=trains.xdoubleu.com",
		"-e", "TRAINS_CLIENT_SECRET=" + secret,
		"-e", "TODOS_URL=https://todos.xdoubleu.com", "-e", "TODOS_HOST=todos.xdoubleu.com",
		"-e", "TODOS_CLIENT_SECRET=" + secret,
		"-e", "GAMES_URL=https://games.xdoubleu.com", "-e", "GAMES_HOST=games.xdoubleu.com",
		"-e", "GAMES_CLIENT_SECRET=" + secret,
		"-e", "MOVIES_URL=https://movies.xdoubleu.com",
		"-e", "MOVIES_HOST=movies.xdoubleu.com",
		"-e", "MOVIES_CLIENT_SECRET=" + secret,
		"-e", "FOOD_URL=https://food.xdoubleu.com", "-e", "FOOD_HOST=food.xdoubleu.com",
		"-e", "FOOD_CLIENT_SECRET=" + secret,
		"-e", "FEEDS_URL=https://feeds.xdoubleu.com", "-e", "FEEDS_HOST=feeds.xdoubleu.com",
		"-e", "FEEDS_CLIENT_SECRET=" + secret,
		"-e", "BOOKS_URL=" + booksURL, "-e", "BOOKS_HOST=books.xdoubleu.com",
		"-e", "BOOKS_CLIENT_SECRET=" + secret,
		"-e", "ALERTS_URL=https://alerts.xdoubleu.com",
		"-e", "ALERTS_HOST=alerts.xdoubleu.com",
		"-e", "ALERTS_ADDRESS=" + echo, "-e", "ALERTS_CLIENT_SECRET=" + secret,
		"-e", "ALERTS_GATEWAY_KEY=" + random(t),
		"-e", "LEARNINGPATHS_URL=https://learningpaths.xdoubleu.com",
		"-e", "LEARNINGPATHS_HOST=learningpaths.xdoubleu.com",
		"-e", "LEARNINGPATHS_CLIENT_SECRET=" + secret,
		"-e", "TASTE_URL=https://taste.xdoubleu.com", "-e", "TASTE_HOST=taste.xdoubleu.com",
		"-e", "TASTE_CLIENT_SECRET=" + secret,
		"-e", "FAMILY_URL=" + familyURL, "-e", "FAMILY_HOST=family.xdoubleu.com",
		"-e", "FAMILY_ADDRESS=" + echo, "-e", "FAMILY_GATEWAY_KEY=" + random(t),
		"-e", "FAMILY_CLIENT_SECRET=" + s.addApp(t, "family", s.movies),
		"-e", "CONNECTIONS_URL=" + connectionsURL,
		"-e", "CONNECTIONS_HOST=connections.xdoubleu.com",
		"-e", "CONNECTIONS_ADDRESS=" + echo,
		"-e", "CONNECTIONS_GATEWAY_KEY=" + random(t),
		// Pocket ID lets everyone in here, to see that the gateway doesn't.
		"-e", "CONNECTIONS_CLIENT_SECRET=" + s.addApp(t, "connections"),
	}
	for _, app := range mcpApps {
		gatewayOptions = append(gatewayOptions, appEnv(app)...)
	}
	s.run(t, "gateway", id+"-gateway", gatewayOptions...)
	s.gateway = s.port(t, "gateway", "443")
	s.secondStep = s.port(t, "gateway", "3001")
	s.healthy(t, s.app)
	s.healthyGateway(t)
	return s
}

// deployPolls replaces Polls as Kamal does: the new one starts healthy next to
// the old one, kamal-proxy switches to it, then the old one stops. Requests keep
// arriving through the gateway the whole time and must not drop.
//
//nolint:gocognit // starts the load loop and the rolling deploy together
func (s *stack) deployPolls(t *testing.T) {
	t.Helper()
	s.run(t, "polls-next", s.name("polls"), s.pollsOptions...)
	nextPort := s.port(t, "polls-next", "8000")
	s.healthy(t, nextPort)

	done := make(chan struct{})
	failures := make(chan string, 100)
	var wg sync.WaitGroup
	url, err := url.Parse(pollsURL)
	require.NoError(t, err)
	owner := s.signedIn(t, s.owner)
	cookie := strings.Join(cookieHeader(owner.jar.Cookies(url)), "; ")
	client := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig:   &tls.Config{RootCAs: s.certPool},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			//nolint:exhaustruct // defaults are fine
			return (&net.Dialer{}).DialContext(ctx, network, s.gateway)
		},
	}}
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet, list, nil)
				if reqErr != nil {
					failures <- reqErr.Error()
					return
				}
				req.Header.Set("Cookie", cookie)
				res, doErr := client.Do(req)
				if doErr != nil {
					failures <- doErr.Error()
					continue
				}
				_ = res.Body.Close()
				if res.StatusCode != http.StatusOK {
					failures <- res.Status
				}
			}
		}()
	}
	docker(t, "exec", s.name("kamal-proxy"), "kamal-proxy", "deploy", "polls",
		"--target", "polls-next:8000", "--host", "polls.xdoubleu.com",
		"--health-check-path", "/healthz", "--forward-headers=true",
		"--deploy-timeout=10s", "--drain-timeout=2s")
	docker(t, "stop", s.name("polls"))
	close(done)
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Errorf("request during Polls deploy failed: %s", failure)
	}
	s.app = nextPort
}

// remove prints what the containers said when a test failed, and cleans up.
func (s *stack) remove(t *testing.T) {
	for _, name := range []string{
		"gateway", "kamal-proxy", "polls-next", "polls", "pocket-id-proxy",
		"pocket-id", "postgres",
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

func (s *stack) healthyGateway(t *testing.T) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: s.certPool, ServerName: "polls.xdoubleu.com"},
	}}
	require.Eventually(t, func() bool {
		req, err := http.NewRequestWithContext(
			t.Context(), http.MethodGet, "https://"+s.gateway+"/healthz", nil)
		if err != nil {
			return false
		}
		req.Host = "polls.xdoubleu.com"
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode < http.StatusMultipleChoices
	}, startTimeout, every, s.gateway)
}

func cookieHeader(cookies []*http.Cookie) []string {
	var out []string
	for _, cookie := range cookies {
		out = append(out, cookie.Name+"="+cookie.Value)
	}
	return out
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
	s.owner = person("owner", s.group, s.food, group("alerts"))
	s.member, s.outsider = person("member", s.group), person("outsider")
	s.stranger = person("stranger", s.food)
	s.movies = group("movies")
	s.watcher = person("watcher", s.movies)
	s.manager = person("manager", group("factory_admin"))
	s.appGroups = map[string]string{
		"food": s.food, "books": s.books, "movies": s.movies,
	}
	allGroups := []string{}
	for app := range access.Programs() {
		id, ok := s.appGroups[app]
		if !ok {
			id = group(app)
			s.appGroups[app] = id
		}
		allGroups = append(allGroups, id)
	}
	s.allApps = person("allapps", allGroups...)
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
