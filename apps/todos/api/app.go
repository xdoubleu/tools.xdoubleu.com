package todos

import (
	"context"
	"embed"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/todos/api/internal/outbound/pocketid"
	tododb "tools.xdoubleu.com/apps/todos/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/todos/api/internal/services"
	"tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// todosURL is where people reach Todos.
const todosURL = "https://todos.xdoubleu.com"

//go:embed migrations/*.sql
var embedMigrations embed.FS

// Option changes how Todos is wired.
type Option func(*Todos)

// WithPocketID points hook keys at a Pocket ID for tests.
func WithPocketID(publicURL, address, webURL string) Option {
	return func(a *Todos) {
		if publicURL == "" || address == "" {
			return
		}
		a.services.Todos.SetHookOAuth(
			pocketid.NewTodoHooks(publicURL, address, webURL+"/hooks/callback"),
		)
	}
}

// WithBoardHookKey sets the deploy-time key the system board hook must carry.
func WithBoardHookKey(key string) Option {
	return func(a *Todos) { a.boardHookKey = key }
}

type Todos struct {
	app.Base
	services     *services.Services
	boardHookKey string
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	options ...Option,
) *Todos {
	//nolint:exhaustruct //services initialised below
	a := &Todos{
		Base:         app.NewBase(ctx, authService, logger, cfg),
		boardHookKey: os.Getenv("BOARD_HOOK_KEY"),
	}
	a.services = services.New(tododb.New(db), authService)
	publicURL, address := os.Getenv("POCKET_ID_URL"), os.Getenv("POCKET_ID_ADDRESS")
	if publicURL != "" && address != "" {
		WithPocketID(publicURL, address, todosURL)(a)
	}
	for _, option := range options {
		option(a)
	}

	return a
}

func (a *Todos) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Todos) Start() error {
	return nil
}

func (a *Todos) GetName() string {
	return "todos"
}

func (a *Todos) GetDisplayName() string {
	return "Todos"
}
