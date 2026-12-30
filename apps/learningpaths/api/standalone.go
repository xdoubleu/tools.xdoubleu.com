package learningpaths

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	lphttp "tools.xdoubleu.com/apps/learningpaths/api/inbound/http"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate"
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
	paths     *services.LearningPathService
	elsewhere Elsewhere
}

// NewStandalone returns Learning paths for a program of its own.
func NewStandalone(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	db postgres.DB,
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
	var reminders services.Reminders = noReminders{}
	if elsewhere.Reminders != nil {
		reminders = elsewhere.Reminders
	} else if elsewhere.Todoist != nil {
		reminders = elsewhere.Todoist
	}
	//nolint:exhaustruct // the program has no settings
	base := app.NewBase(ctx, authService, logger, config.Config{})
	paths := services.NewLearningPathService(
		base.Logger, pathsStore(db), books, feeds, reminders,
	)
	if todosReminders, ok := reminders.(*services.TodosReminders); ok {
		todosReminders.SetResolver(paths.ResolveItemLinks)
	}
	return Standalone{
		Base:      &base,
		paths:     paths,
		elsewhere: elsewhere,
	}
}

// GetName returns the app's name.
func (s Standalone) GetName() string { return name }

// ApplyMigrations brings the app's schema up to date.
func (s Standalone) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return s.ApplyMigrationsFromFS(ctx, db, embedMigrations, name)
}

// Routes adds the plain HTTP API, for the users of learning paths.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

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

type noFeeds struct{}

func (noFeeds) GetFeedItem(
	context.Context, string, uuid.UUID,
) (*LinkedFeedItem, error) {
	return nil, services.ErrAppUnavailable
}

type noReminders struct{}

func (noReminders) SyncUser(context.Context, string) error { return nil }

func (noReminders) ClearTasks(context.Context, string, []domain.Module) error {
	return nil
}

func (noReminders) DeletePath(
	context.Context, string, *domain.LearningPath, []domain.Module,
) error {
	return nil
}
