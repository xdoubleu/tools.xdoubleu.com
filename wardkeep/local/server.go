package local

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"tools.xdoubleu.com/wardkeep/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/wardkeep/services"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 5 * time.Second
)

// ErrNotLoopback means the listen address would expose the board beyond this
// machine, where it has no login.
var ErrNotLoopback = errors.New("the listen address must be a loopback address")

// loopbackHost reports whether host names this machine's loopback interface.
func loopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && ip.IsLoopback()
}

// ValidateAddr refuses a listen address that is not a loopback host with a port.
func ValidateAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if !loopbackHost(host) {
		return fmt.Errorf("%w: %q", ErrNotLoopback, addr)
	}
	return nil
}

// Listen binds a validated loopback address.
func Listen(ctx context.Context, addr string) (net.Listener, error) {
	if err := ValidateAddr(addr); err != nil {
		return nil, err
	}
	return (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
}

// HandlerDeps is what the board handler serves; a new feature adds a field.
type HandlerDeps struct {
	Svc      *services.Services
	Accounts *JobAccounts // the job tools' MCP endpoint is served when set
	UI       fs.FS        // the built SPA
	Logger   *slog.Logger
	Settings *Settings       // the settings page and its API when set
	GitHub   *GitHubSettings // the GitHub App's Settings and webhook when set
}

// Handler serves the board's RPCs, the job tools' MCP endpoint (when accounts is
// set) and the built SPA from ui, checking every
// request's Host so a page on another origin cannot reach it by DNS rebinding.
func Handler(
	svc *services.Services, accounts *JobAccounts, ui fs.FS, logger *slog.Logger,
) http.Handler {
	return NewHandler(HandlerDeps{
		Svc: svc, Accounts: accounts, UI: ui, Logger: logger,
		Settings: nil, GitHub: nil,
	})
}

// NewHandler is Handler with the optional parts of d mounted.
func NewHandler(d HandlerDeps) http.Handler {
	svc, accounts, ui, logger := d.Svc, d.Accounts, d.UI, d.Logger
	settings, gh := d.Settings, d.GitHub
	server := connect.NewServer()
	factoryv1connect.RegisterTaskServiceHandler(server, newTaskHandler(svc))
	factoryv1connect.RegisterRepoServiceHandler(server, &repoHandler{svc: svc})

	mux := http.NewServeMux()
	connecthttp.Mount(postMux{mux: mux}, server)
	if accounts != nil {
		mcpRoutes(mux, svc, accounts)
	}
	if settings != nil {
		settings.register(mux)
	}
	routinesAPI{svc: svc}.register(mux)
	mux.HandleFunc("GET /env.js", serveEnv)
	mux.Handle("GET /", spa(ui))
	if gh == nil {
		return localOnly(logger, withActor(mux))
	}
	mux.HandleFunc("GET /local/github-app", gh.handleStatus)
	mux.HandleFunc("PUT /local/github-app", gh.handleSave)
	local := localOnly(logger, withActor(mux))
	outer := http.NewServeMux()
	outer.HandleFunc("POST /github-webhook", gh.webhookHandler(logger))
	outer.Handle("/", local)
	return outer
}

// postMux mounts each Connect procedure as a POST route.
type postMux struct{ mux *http.ServeMux }

func (m postMux) Handle(pattern string, h http.Handler) {
	m.mux.Handle("POST "+pattern, h)
}

// serveEnv is the runtime config the SPA reads: an empty API_URL makes its calls
// go to the origin that served it.
func serveEnv(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`window.__ENV__={API_URL:"",SENTRY_DSN_WEB:"",` +
		`RELEASE:"local",KOBO_GATEWAY_RELEASE:"",POSTHOG_KEY:"",POSTHOG_HOST:""};`))
}

// spa serves a file of the build, or its index.html for a client route.
func spa(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if info, err := fs.Stat(ui, name); name == "" || err != nil || info.IsDir() {
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}

// localOnly refuses a request whose Host is not a loopback name.
func localOnly(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if !loopbackHost(host) {
			logger.WarnContext(r.Context(), "refused a non-loopback host", "host", r.Host)
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Serve serves h on ln until ctx ends.
func Serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: readHeaderTimeout}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
