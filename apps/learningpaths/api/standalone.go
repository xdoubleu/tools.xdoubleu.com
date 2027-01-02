package learningpaths

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	lphttp "tools.xdoubleu.com/apps/learningpaths/api/inbound/http"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/auth"
	todoclient "tools.xdoubleu.com/common/api/clients/todos"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/rest"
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

// Elsewhere is what the app gets from outside itself. Each may be nil: the
// pages then say so and the rest keeps working.
type Elsewhere struct {
	Books     Books
	Feeds     Feeds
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
	base := app.NewBase(ctx, authService, logger, cfg)
	servicesAll := wireServices(
		base.Logger, authService, cfg, db, books, feeds, elsewhere.Reminders,
	)
	paths := servicesAll.LearningPaths
	if todosReminders, ok := servicesAll.Reminders.(*services.TodosReminders); ok {
		todosReminders.SetResolver(paths.ResolveItemLinks)
	}
	return Standalone{
		Base:      &base,
		db:        db,
		paths:     paths,
		services:  servicesAll,
		elsewhere: elsewhere,
	}
}

// GetName returns the app's name.
func (s Standalone) GetName() string { return name }

// ApplyMigrations brings the app's schema up to date.
func (s Standalone) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return s.ApplyMigrationsFromFS(ctx, db, embedMigrations, name)
}

// Start does nothing; reminders sync as paths change.
func (s Standalone) Start() error {
	return nil
}

// Shutdown drains background tasks.
func (s Standalone) Shutdown(ctx context.Context) error {
	return errors.Join(s.Base.Shutdown(ctx))
}

// Routes adds the plain HTTP API, for the users of learning paths.
func (s Standalone) Routes(_ string, r *gate.Router) {
	s.api(r)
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
			Books: s.elsewhere.Books,
			Feeds: s.elsewhere.Feeds,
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
