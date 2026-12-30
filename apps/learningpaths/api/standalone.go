package learningpaths

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	lphttp "tools.xdoubleu.com/apps/learningpaths/api/inbound/http"
	"tools.xdoubleu.com/apps/learningpaths/api/inbound/jobs"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/rest"
	todoclient "tools.xdoubleu.com/platform/api/todos"
)

// Books is what Learning paths asks the Books app.
type Books interface {
	services.BookLookup
	services.BookSearch
}

// Feeds is what Learning paths asks the Feeds app.
type Feeds interface {
	services.FeedItemLookup
	services.FeedSearch
}

// Todoist is the reminders, and the account they go to.
type Todoist interface {
	services.Reminders
	services.TodoistAccount
}

// Elsewhere is what the app gets from outside itself. Each may be nil: the
// pages then say so and the rest keeps working.
type Elsewhere struct {
	Books     Books
	Feeds     Feeds
	Todoist   Todoist
	Reminders services.Reminders
}

// Standalone is Learning paths in a program of its own: only the plain HTTP API,
// without what the old server still serves.
type Standalone struct {
	*app.Base
	db        postgres.DB
	paths     *services.LearningPathService
	services  *services.Services
	elsewhere Elsewhere
	jobQueue  *jobqueue.JobQueue
	resyncJob *jobs.TodoistResyncJob
}

// NewStandalone returns Learning paths for a program of its own.
func NewStandalone(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	db postgres.DB,
	cfg config.Config,
	elsewhere Elsewhere,
) Standalone {
	var books services.BookLookup = noBooks{}
	if elsewhere.Books != nil {
		books = elsewhere.Books
	}
	var feeds services.FeedItemLookup = noFeeds{}
	if elsewhere.Feeds != nil {
		feeds = elsewhere.Feeds
	}
	var reminders services.Reminders
	if elsewhere.Reminders != nil {
		reminders = elsewhere.Reminders
	} else if elsewhere.Todoist != nil {
		reminders = elsewhere.Todoist
	}
	base := app.NewBase(ctx, authService, logger, cfg)
	var sealer *crypto.Sealer
	if cfg.EncryptionKey != "" {
		var err error
		sealer, err = crypto.New(cfg.EncryptionKey)
		if err != nil {
			logger.Error("cannot read the encryption key; Todoist connections are unreadable",
				slog.Any("error", err))
			sealer = nil
		}
	}
	servicesAll, resyncJob := wireServices(
		base.Logger, authService, cfg, db, sealer, books, feeds, reminders,
	)
	if cfg.TodoistOAuthClientID != "" {
		elsewhere.Todoist = servicesAll.Todoist
	}
	paths := servicesAll.LearningPaths
	if todosReminders, ok := servicesAll.Reminders.(*services.TodosReminders); ok {
		todosReminders.SetResolver(paths.ResolveItemLinks)
	}
	jobQueue := jobqueue.NewJobQueue(base.Ctx, logger, 1, jobQueueSize, db)
	return Standalone{
		Base:      &base,
		db:        db,
		paths:     paths,
		services:  servicesAll,
		elsewhere: elsewhere,
		jobQueue:  jobQueue,
		resyncJob: resyncJob,
	}
}

// GetName returns the app's name.
func (s Standalone) GetName() string { return name }

// ApplyMigrations brings the app's schema up to date.
func (s Standalone) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return s.ApplyMigrationsFromFS(ctx, db, embedMigrations, name)
}

// Start adds the reminder resync job.
func (s Standalone) Start() error {
	if s.resyncJob == nil {
		return nil
	}
	return s.jobQueue.AddJob(
		observability.NewTrackedJob(s.resyncJob, s.db),
		func(_ string, _ bool, _ *time.Time) {},
	)
}

// Shutdown drains background tasks, then the job queue.
func (s Standalone) Shutdown(ctx context.Context) error {
	return errors.Join(s.Base.Shutdown(ctx), s.jobQueue.Wait(ctx))
}

// Routes adds the plain HTTP API, for the users of learning paths.
func (s Standalone) Routes(prefix string, r *gate.Router) {
	s.api(r)
	// The Todoist OAuth callback is a plain HTTP redirect, not JSON.
	r.Users().HandleFunc(
		"GET /"+prefix+"/oauth/todoist/callback",
		s.todoistOAuthCallbackRoute(),
	)
}

func (s Standalone) todoistOAuthCallbackRoute() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state := r.URL.Query().Get("state")
		code := r.URL.Query().Get("code")
		userID := ""
		if user := contexttools.GetValue[shareddomain.User](
			r.Context(), constants.UserContextKey,
		); user != nil {
			userID = user.ID
		}
		webURL := s.Config.WebURL
		if webURL == "" {
			webURL = s.Config.APIURL
		}
		_, err := s.services.Todoist.HandleCallback(r.Context(), userID, state, code)
		if err != nil {
			s.Logger.ErrorContext(r.Context(), "todoist oauth callback failed",
				slog.Any("error", err))
			http.Redirect(w, r, webURL+"/settings?todoist_error=1", http.StatusFound)
			return
		}
		http.Redirect(w, r, webURL+"/settings?todoist_connected=1", http.StatusFound)
	}
}

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	return s.api(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(name),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Learning paths")
	lphttp.New(
		s.paths,
		lphttp.Elsewhere{
			Books:   s.elsewhere.Books,
			Feeds:   s.elsewhere.Feeds,
			Todoist: s.elsewhere.Todoist,
		},
		s.Logger,
	).Owned(api.On(r.Users()))
	return api
}

// NewTodosReminders builds the Todos-backed reminders on db.
func NewTodosReminders(
	db postgres.DB, address, key string, logger *slog.Logger,
) services.Reminders {
	return services.NewTodosReminders(
		pathsStore(db), todoclient.NewClient(address, key), logger,
	)
}

type noBooks struct{}

func (noBooks) GetLibraryBook(
	context.Context, string, uuid.UUID,
) (*LinkedBook, error) {
	return nil, services.ErrAppUnavailable
}

func (noBooks) EnsureLibraryBook(
	context.Context, string, string, string, string,
) (uuid.UUID, error) {
	return uuid.Nil, services.ErrAppUnavailable
}

func (noBooks) SearchBooks(
	context.Context, string, string,
) ([]domain.LinkChoice, error) {
	return nil, services.ErrAppUnavailable
}

type noFeeds struct{}

func (noFeeds) GetFeedItem(
	context.Context, string, uuid.UUID,
) (*LinkedFeedItem, error) {
	return nil, services.ErrAppUnavailable
}

func (noFeeds) SearchFeedItems(
	context.Context, string, string,
) ([]domain.LinkChoice, error) {
	return nil, services.ErrAppUnavailable
}
