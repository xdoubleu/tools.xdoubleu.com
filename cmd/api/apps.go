package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	books "tools.xdoubleu.com/apps/books/api"
	factory "tools.xdoubleu.com/apps/factory/api"
	"tools.xdoubleu.com/apps/factory/api/outbound/githubapp"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	food "tools.xdoubleu.com/apps/food/api"
	games "tools.xdoubleu.com/apps/games/api"
	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	movies "tools.xdoubleu.com/apps/movies/api"
	polls "tools.xdoubleu.com/apps/polls/api"
	taste "tools.xdoubleu.com/apps/taste/api"
	todos "tools.xdoubleu.com/apps/todos/api"
	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/cmd/wiring"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/account"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/home"
	"tools.xdoubleu.com/platform/api/identity/agentaccounts"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/notifications"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

type Apps []App

// Platform holds the services every deployment needs, such as the factory
// board. They sit outside Apps: their migrations run first and stay fatal.
type Platform []App

type App interface {
	Routes(prefix string, r *gate.Router)
	ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error
	GetName() string
	GetDisplayName() string
	GetDomain() string
	Start() error
	// Shutdown drains the app's background tasks and jobs until ctx is done.
	Shutdown(ctx context.Context) error
}

// WorkersStarter is implemented by apps with jobs for the workers role; the
// workers role calls it instead of Start.
type WorkersStarter interface {
	StartWorkers() error
}

// MCPToolProvider is optionally implemented by apps exposing tools on
// /apps/mcp.
type MCPToolProvider interface {
	RegisterMCPTools(srv *mcp.Server)
}

func NewApps(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	notifications *notifications.Service,
	appUsersRepo *account.AppUsersRepository,
	familyRepo *family.Repository,
	authSealer *crypto.Sealer,
	sentryClient sentryapi.Client,
) (*Platform, *Apps, *books.Books, *feeds.Feeds, home.Sources) {
	var platform Platform = []App{}
	var apps Apps = []App{}

	// Migrations run in registration order. books adopts tables from the backlog
	// schema before games' migration drops it; feeds copies data out of books'
	// reading-era tables before they're dropped, so it follows books.
	booksApp := books.New(ctx, authService, logger, cfg, db)
	if notifications != nil {
		booksApp.SetReportMailer(notifications, cfg.WebURL)
	}
	apps.addApp(booksApp)
	feedsApp := feeds.New(ctx, authService, logger, cfg, db, notifications, appUsersRepo)
	apps.addApp(feedsApp)
	gamesApp := games.New(ctx, authService, logger, cfg, db)
	apps.addApp(gamesApp)
	foodApp := food.New(ctx, authService, logger, cfg, db, familyRepo)
	apps.addApp(foodApp)
	// trains has no schema dependencies, so its position is free.
	apps.addApp(trains.New(ctx, authService, logger, cfg, db))
	// learningpaths has no schema dependencies. It takes booksApp/feedsApp to
	// resolve linked resources, and authSealer for its own per-user Todoist
	// OAuth connections.
	learningpathsApp := learningpaths.New(
		ctx,
		authService, logger, cfg, db, authSealer,
		wiring.LearningBooks(booksApp), wiring.LearningFeeds(feedsApp),
	)
	apps.addApp(learningpathsApp)
	// movies has no schema dependencies.
	moviesApp := movies.New(ctx, authService, logger, cfg, db, familyRepo)
	apps.addApp(moviesApp)
	// todos has no schema dependencies.
	apps.addApp(todos.New(ctx, authService, logger, cfg, db))
	// polls has no schema dependencies.
	apps.addApp(polls.New(ctx, authService, logger, cfg, db))

	// factory is platform: no schema dependencies, and it imports no app
	// (depguard).
	var factoryOpts []factory.Option
	if stepUp, ok := authService.(factory.StepUp); ok {
		factoryOpts = append(factoryOpts, factory.WithStepUp(stepUp))
	}
	if invalidator, ok := authService.(interface{ InvalidateUserCache() }); ok {
		jobAccounts := agentaccounts.NewStore(
			db, invalidator.InvalidateUserCache, mcptools.ObservabilityGrant,
		)
		factoryOpts = append(factoryOpts, factory.WithJobAccounts(jobAccounts))
	}
	factoryOpts = append(factoryOpts, factoryGitHubOptions(cfg, logger)...)
	factoryOpts = append(factoryOpts,
		factory.WithSentry(sentryClient),
		factory.WithGitHubWebhookSecret(cfg.FactoryGitHubWebhookSecret),
		factory.WithAlertTrigger(cfg.FactoryAlertWebhookSecret),
		factory.WithSentryHook(cfg.SentryHookSecret),
		factory.WithSlackBot(cfg.FactorySlackBotToken, cfg.FactorySlackChannel),
		factory.WithSlack(cfg.FactorySlackWebhookURL, cfg.WebURL),
		reporterMailOption(appUsersRepo, notifications))
	factoryApp := factory.New(ctx, authService, logger, cfg, db, factoryOpts...)
	platform = append(platform, factoryApp)

	// taste reads every media app through its exported ListConsumption, so it
	// follows them. It also owns the favourite shows, whose migrations keep the
	// "podcasts" schema.
	apps.addApp(taste.New(
		ctx,
		authService, logger, cfg, db, familyRepo, notifications,
		taste.Catalogs{
			Books:  booksApp.FindBook,
			Movies: moviesApp.FindTitle,
			Games:  gamesApp.FindGame,
			Feeds:  feedsApp.FindSource,
			// Podcasts is taste's own.
			Podcasts: nil,

			WantBook:  booksApp.WantBook,
			WantTitle: moviesApp.WantTitle,
			SeenBook:  booksApp.MarkBookSeen,
			SeenTitle: moviesApp.MarkTitleSeen,
		},
		booksApp, feedsApp, gamesApp, moviesApp,
	))

	return &platform, &apps, booksApp, feedsApp, homeApps{
		Books:         booksApp,
		Feeds:         feedsApp,
		MealPlans:     foodApp,
		ShoppingList:  foodApp,
		Movies:        moviesApp,
		LearningPaths: learningpathsApp,
		Factory:       factoryApp,
	}.sources()
}

// Start runs each app's jobs for the role: every app's Start for web, only
// StartWorkers of apps that have one for workers.
func (apps *Apps) Start(role string) error {
	for _, app := range *apps {
		if role == config.RoleWorkers {
			if w, ok := app.(WorkersStarter); ok {
				if err := w.StartWorkers(); err != nil {
					return err
				}
			}
			continue
		}
		if err := app.Start(); err != nil {
			return err
		}
	}
	return nil
}

// Shutdown drains every app in turn; ctx bounds the whole drain.
func (apps *Apps) Shutdown(ctx context.Context) error {
	errs := make([]error, 0, len(*apps))
	for _, app := range *apps {
		if err := app.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", app.GetName(), err))
		}
	}
	return errors.Join(errs...)
}

const (
	appBooks = "books"
	appFeeds = "feeds"
)

// appDependsOn lists the apps whose schema an app's migration relies on; an
// app is skipped when one of them failed. Registration order already respects
// it.
//
//nolint:gochecknoglobals //static registration data
var appDependsOn = map[string][]string{
	appFeeds:        {appBooks},
	"games":         {appBooks},
	"learningpaths": {appBooks, appFeeds},
}

// DisabledApps maps an app's name to why it is disabled.
type DisabledApps map[string]error

// ApplyMigrations migrates each app in order. A failing app, or one whose
// dependency failed, is returned as disabled instead of aborting the rest.
func (apps *Apps) ApplyMigrations(
	ctx context.Context,
	db *pgxpool.Pool,
) DisabledApps {
	disabled := DisabledApps{}
	for _, app := range *apps {
		name := app.GetName()
		skipped := false
		for _, dep := range appDependsOn[name] {
			if _, failed := disabled[dep]; failed {
				disabled[name] = fmt.Errorf("dependency %s is disabled", dep)
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}
		if err := app.ApplyMigrations(ctx, db); err != nil {
			disabled[name] = err
		}
	}
	return disabled
}

// Without returns the apps not in disabled.
func (apps *Apps) Without(disabled DisabledApps) *Apps {
	if len(disabled) == 0 {
		return apps
	}
	enabled := make(Apps, 0, len(*apps))
	for _, app := range *apps {
		if _, off := disabled[app.GetName()]; !off {
			enabled = append(enabled, app)
		}
	}
	return &enabled
}

// Names returns the disabled app names, sorted.
func (d DisabledApps) Names() []string {
	names := make([]string, 0, len(d))
	for name := range d {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Routes adds every app's routes, each behind its own gate, and returns them.
func (apps *Apps) Routes(
	mux *http.ServeMux, logger *slog.Logger, signIn gate.SignIn,
) []gate.Route {
	var routes []gate.Route
	for _, app := range *apps {
		router := gate.New(mux, logger, signIn, access.Of(app.GetName()))
		app.Routes(app.GetName(), router)
		routes = append(routes, router.Routes()...)
	}
	return routes
}

func (apps *Apps) addApp(app App) {
	*apps = append(*apps, app)
}

// factoryGitHubOptions lets jobs push when the factory GitHub App is set up. Unset,
// there is nothing to do; half set, or a key that doesn't parse, it says so and
// leaves pushing off rather than refusing to start.
func factoryGitHubOptions(cfg config.Config, logger *slog.Logger) []factory.Option {
	gh, err := githubapp.New(cfg.FactoryGitHubAppID, cfg.FactoryGitHubAppKey)
	if err == nil {
		return []factory.Option{factory.WithGitHub(gh)}
	}
	if cfg.FactoryGitHubAppID != "" || cfg.FactoryGitHubAppKey != "" {
		logger.Warn("factory GitHub App is not usable; jobs will not push", "error", err)
	}
	return nil
}

// Start runs the platform services' jobs for the role.
func (p *Platform) Start(role string) error { return (*Apps)(p).Start(role) }

// Shutdown drains every platform service in turn.
func (p *Platform) Shutdown(ctx context.Context) error {
	return (*Apps)(p).Shutdown(ctx)
}

// ApplyMigrations migrates the platform services; any failure is fatal.
func (p *Platform) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	for _, svc := range *p {
		if err := svc.ApplyMigrations(ctx, db); err != nil {
			return fmt.Errorf("%s: %w", svc.GetName(), err)
		}
	}
	return nil
}

func (p *Platform) Routes(
	mux *http.ServeMux, logger *slog.Logger, signIn gate.SignIn,
) []gate.Route {
	return (*Apps)(p).Routes(mux, logger, signIn)
}

// services is every platform service followed by every app.
func (app *Application) services() []App {
	return joinServices(*app.platform, *app.apps)
}

func joinServices(platform Platform, apps Apps) []App {
	all := make([]App, 0, len(platform)+len(apps))
	all = append(all, platform...)

	return append(all, apps...)
}

type userByID interface {
	GetByID(ctx context.Context, id string) (*domain.User, error)
}

type mailQueue interface {
	EnqueueTo(to, subject, body string, onResult notifications.OnResult)
}

// reporterMailOption emails the user who reported a problem when its task is Done.
func reporterMailOption(users userByID, queue mailQueue) factory.Option {
	return factory.WithReporterMail(reporterEmail(users), reporterSend(queue))
}

func reporterEmail(
	users userByID,
) func(ctx context.Context, userID string) (string, error) {
	return func(ctx context.Context, userID string) (string, error) {
		u, err := users.GetByID(ctx, userID)
		if err != nil {
			return "", err
		}
		return u.Email, nil
	}
}

func reporterSend(queue mailQueue) func(to, subject, body string) {
	return func(to, subject, body string) { queue.EnqueueTo(to, subject, body, nil) }
}
