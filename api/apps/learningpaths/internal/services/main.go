package services

import (
	"log/slog"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/oauthconn"
)

type Services struct {
	Auth          auth.Service
	LearningPaths *LearningPathService
	Todoist       *TodoistService
}

// Stores are the storage ports the services run on.
type Stores struct {
	Paths     PathStore
	Progress  ItemProgressStore
	SyncPaths SyncPathReader
	Links     TodoistLinkStore
}

// New wires the services over the given storage and the books/feeds ports.
func New(
	logger *slog.Logger,
	stores Stores,
	connections TodoistConnections,
	authService auth.Service,
	todoistConf *oauth2.Config,
	books BookLookup,
	feeds FeedItemLookup,
) *Services {
	todoist := NewTodoistService(
		connections, stores.SyncPaths, stores.Links, todoistConf,
		oauthconn.NewStateStore(),
	)
	learningPaths := &LearningPathService{
		logger:   logger,
		paths:    stores.Paths,
		progress: stores.Progress,
		books:    books,
		feeds:    feeds,
		todoist:  todoist,
	}
	todoist.resolveItems = learningPaths.resolveItemLinks
	return &Services{
		Auth:          authService,
		LearningPaths: learningPaths,
		Todoist:       todoist,
	}
}
