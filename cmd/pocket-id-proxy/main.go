package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tools.xdoubleu.com/platform/api/identity/pocketidapi"
)

const (
	defaultPort     = "8080"
	timeout         = 5 * time.Second
	shutdownTimeout = 10 * time.Second
)

type config struct {
	address, resource, clientID, clientSecret, port string
	upstream                                        *url.URL
}

func readConfig(env func(string) string) (config, error) {
	clientID := env("POCKET_ID_CLIENT_ID")
	if clientID == "" {
		clientID = "gateway-api"
	}
	values := []struct{ name, value string }{
		{"POCKET_ID_ADDRESS", env("POCKET_ID_ADDRESS")},
		{"POCKET_ID_URL", strings.TrimRight(env("POCKET_ID_URL"), "/")},
		{"POCKET_ID_CLIENT_SECRET", env("POCKET_ID_CLIENT_SECRET")},
	}
	for _, each := range values {
		if each.value == "" {
			return config{}, fmt.Errorf("%s is required", each.name)
		}
	}
	address := values[0].value
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	upstream, err := url.Parse(address)
	if err != nil || upstream.Host == "" {
		return config{}, errors.New("POCKET_ID_ADDRESS is not a URL")
	}
	port := env("PORT")
	if port == "" {
		port = defaultPort
	}
	return config{
		address:  strings.TrimRight(upstream.String(), "/"),
		resource: values[1].value + "/api",
		clientID: clientID, clientSecret: values[2].value,
		port: port, upstream: upstream,
	}, nil
}

func newServer(cfg config) *http.Server {
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	source := pocketidapi.NewTokenSource(
		cfg.address, cfg.resource, cfg.clientID, cfg.clientSecret, client,
	)
	return &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           pocketidapi.NewProxy(source, cfg.upstream, client),
		ReadHeaderTimeout: timeout,
		ReadTimeout:       timeout,
		WriteTimeout:      timeout,
		IdleTimeout:       time.Minute,
	}
}

func serve(ctx context.Context, cfg config) error {
	serveErr := make(chan error, 1)
	server := newServer(cfg)
	go func() { serveErr <- server.ListenAndServe() }()
	slog.InfoContext(ctx, "pocket-id-proxy listening", "port", cfg.port)
	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(
			context.Background(), shutdownTimeout,
		)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func run(env func(string) string) error {
	cfg, err := readConfig(env)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(
		context.Background(), syscall.SIGINT, syscall.SIGTERM,
	)
	defer stop()
	return serve(ctx, cfg)
}

func main() {
	if err := run(os.Getenv); err != nil {
		slog.Error("pocket-id-proxy", "error", err)
		os.Exit(1)
	}
}
