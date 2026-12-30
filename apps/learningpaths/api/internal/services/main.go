package services

import (
	"log/slog"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/oauthconn"
)

type Services struct {
	Auth          auth.Service
	LearningPaths *LearningPathService
	Todoist       *TodoistService
	Reminders     Reminders
}

// New wires the services over the given storage and the books/feeds ports.
// reminders is where path reminders go; without one the legacy Todoist service
// is used so old callers keep working.
func New(
	logger *slog.Logger,
	store LearningPathsStore,
	connections TodoistConnections,
	authService auth.Service,
	todoistConf *oauth2.Config,
	vendor TodoistVendor,
	books BookLookup,
	feeds FeedItemLookup,
	reminders Reminders,
) *Services {
	todoist := NewTodoistService(
		connections, store, todoistConf, oauthconn.NewStateStore(), vendor,
	)
	if reminders == nil {
		reminders = todoist
	}
	learningPaths := NewLearningPathService(logger, store, books, feeds, reminders)
	todoist.resolveItems = learningPaths.resolveItemLinks
	if todosReminders, ok := reminders.(*TodosReminders); ok {
		todosReminders.resolveItems = learningPaths.resolveItemLinks
	}
	return &Services{
		Auth:          authService,
		LearningPaths: learningPaths,
		Todoist:       todoist,
		Reminders:     reminders,
	}
}
