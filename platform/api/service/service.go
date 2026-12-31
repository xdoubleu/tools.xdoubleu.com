// Package service runs one app on its own, behind the gateway. The gateway signs
// visitors in; the app only hears who they are. The app's pages come from a Node
// server in the same container, which is the only one that reaches the app's API.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // The container has no time zones of its own.

	"github.com/getsentry/sentry-go"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/justinas/alice"
	"golang.org/x/sync/errgroup"

	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/sentrytools"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/communication/httptools"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/jobqueue"
	platformmcp "tools.xdoubleu.com/platform/api/mcp"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/middleware"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/push"
)

const (
	address        = ":8000"
	apiAddress     = "127.0.0.1:8001"
	pagesAddress   = "127.0.0.1:3000"
	metricsAddress = ":8003"

	dbMaxConns       = 5
	dbMaxIdleTime    = "15m"
	dbTimeoutSeconds = 10
	dbRetrySleep     = 2 * time.Second
	dbMaxRetry       = 20 * time.Second

	maxBodyBytes = 1 << 20
	readTimeout  = 5 * time.Second
	// As long as an upload of a large book takes to be looked at.
	writeTimeout    = 30 * time.Second
	shutdownTimeout = 10 * time.Second
	flushTimeout    = 2 * time.Second
)

// App is what an app brings along.
type App interface {
	ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error
	Routes(prefix string, r *gate.Router)
	Shutdown(ctx context.Context) error
}

// Worker is an App with jobs that run on a schedule, such as every night.
type Worker interface {
	// Start adds the jobs to their queue. Shutdown waits for the ones that run.
	Start() error
}

// Direct is an App that devices or other programs call as they please, with any
// method, header or body. Those requests skip the page server.
type Direct interface {
	// DirectPath is what the addresses for them start with. The gateway lets
	// everyone in there, so the app checks who it is.
	DirectPath() string
}

// Metrics is an App whose Prometheus metrics are scraped on an internal port
// that neither the gateway nor the pages reach.
type Metrics interface {
	MetricsHandler() http.Handler
}

// MCP is an App with tools for programs such as Claude. The gateway reaches them
// at StandalonePath with the app's own key, never through the pages.
type MCP interface {
	RegisterMCPTools(t *mcptools.Tools)
}

// Run serves the app called name until the container is asked to stop. pages is
// the command that starts its page server.
func Run(
	name string,
	start func(context.Context, *slog.Logger, *pgxpool.Pool) App,
	pages ...string,
) error {
	set, err := readSettings(name, os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(
		context.Background(), syscall.SIGTERM, os.Interrupt,
	)
	defer stop()
	return run(ctx, name, set, start, pages)
}

func run(
	ctx context.Context,
	name string,
	set settings,
	start func(context.Context, *slog.Logger, *pgxpool.Pool) App,
	pages []string,
) error {
	err := startSentry(set)
	if err != nil {
		return err
	}
	defer sentry.Flush(flushTimeout)
	logger := slog.New(sentrytools.NewLogHandler(
		set.env, slog.NewTextHandler(os.Stdout, nil),
	))

	db, err := postgres.Connect(
		logger, set.dsn, dbMaxConns, dbMaxIdleTime,
		dbTimeoutSeconds, dbRetrySleep, dbMaxRetry,
	)
	if err != nil {
		return err
	}
	defer db.Close()

	var pushSvc *push.Service
	if set.push.Enabled() {
		if err = push.Migrate(ctx, db); err != nil {
			return err
		}
		pushSvc = push.NewService(
			push.NewPostgresStore(db),
			push.NewWebPushSender(set.push),
			set.push.PublicKey,
			logger,
		)
		ctx = push.WithService(ctx, pushSvc)
	}
	app := start(ctx, logger, db)
	if err = app.ApplyMigrations(ctx, db); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	if err = startJobs(ctx, app, db); err != nil {
		return errors.Join(err, app.Shutdown(context.WithoutCancel(ctx)))
	}
	api, err := apiHandler(name, app, set.gatewayKey, pushSvc, logger)
	if err != nil {
		return err
	}

	tasks, ctx := errgroup.WithContext(ctx)
	tasks.Go(func() error { return runPages(ctx, pages) })
	servers := map[string]http.Handler{
		apiAddress: api,
		address:    front(set.gatewayKey, pagesURL(), directly(app, api), logger),
	}
	if asked, ok := app.(Asked); ok {
		servers[askersAddress] = askersHandler(name, asked, set.askerKeys, logger)
	}
	if metrics, ok := app.(Metrics); ok {
		servers[metricsAddress] = metrics.MetricsHandler()
	}
	for addr, handler := range servers {
		tasks.Go(func() error {
			return httptools.Serve(
				ctx, logger, newServer(addr, handler), set.env, shutdownTimeout,
			)
		})
	}
	return errors.Join(tasks.Wait(), app.Shutdown(context.WithoutCancel(ctx)))
}

func startJobs(ctx context.Context, app App, db *pgxpool.Pool) error {
	worker, ok := app.(Worker)
	if !ok {
		return nil
	}
	if err := jobqueue.CreateTable(ctx, db); err != nil {
		return fmt.Errorf("the table with job runs: %w", err)
	}
	if err := worker.Start(); err != nil {
		return fmt.Errorf("jobs: %w", err)
	}
	return nil
}

func apiHandler(
	name string, app App, gatewayKey string, pushSvc *push.Service, logger *slog.Logger,
) (http.Handler, error) {
	mux := http.NewServeMux()
	router := gate.New(mux, logger, Visitor{}, access.Of(name))
	app.Routes(name, router)
	if provider, ok := app.(MCP); ok {
		mux.Handle(
			platformmcp.StandalonePath,
			standaloneMCP(name, gatewayKey, provider, logger),
		)
	}
	if pushSvc != nil {
		pushSvc.Routes(router)
	}
	report, err := sentrytools.Middleware()
	if err != nil {
		return nil, err
	}
	return alice.New(middleware.Minimal(logger)...).
		Append(report, middleware.MaxBodyBytes(maxBodyBytes)).Then(mux), nil
}

// standaloneMCP builds an app's own MCP server: only its tools, behind the
// app's gateway key and the agent rights the gateway passes on.
func standaloneMCP(
	name, gatewayKey string, provider MCP, logger *slog.Logger,
) http.Handler {
	srv := platformmcp.NewServer(logger, name)
	provider.RegisterMCPTools(mcptools.NewTools(srv, access.Of(name)))
	return platformmcp.GatewayAgentRoute(
		gatewayKey, platformmcp.StreamableHandler(logger, srv),
	)
}

func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:         addr,
		Handler:      handler,
		IdleTimeout:  time.Minute,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
	}
}

func startSentry(set settings) error {
	_, err := sentrytools.Init(set.env, sentry.ClientOptions{
		Dsn:                   set.sentryDSN,
		Environment:           set.env,
		Release:               set.release,
		BeforeSend:            observability.ScrubSentryEvent,
		BeforeSendTransaction: observability.ScrubSentryEvent,
	})
	return err
}

func pagesURL() *url.URL {
	return &url.URL{Scheme: "http", Host: pagesAddress}
}
