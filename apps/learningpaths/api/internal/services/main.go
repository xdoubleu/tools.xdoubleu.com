package services

import (
	"log/slog"

	"tools.xdoubleu.com/platform/api/auth"
)

type Services struct {
	Auth          auth.Service
	LearningPaths *LearningPathService
	Reminders     Reminders
}

// New wires the services over the given storage and the books/feeds ports.
// reminders is where path reminders go; without one no reminders are synced.
func New(
	logger *slog.Logger,
	store LearningPathsStore,
	authService auth.Service,
	books BookLookup,
	feeds FeedItemLookup,
	reminders Reminders,
) *Services {
	if reminders == nil {
		reminders = NewTodosReminders(store, nil, logger)
	}
	learningPaths := NewLearningPathService(logger, store, books, feeds, reminders)
	if todosReminders, ok := reminders.(*TodosReminders); ok {
		todosReminders.SetResolver(learningPaths.ResolveItemLinks)
	}
	return &Services{
		Auth:          authService,
		LearningPaths: learningPaths,
		Reminders:     reminders,
	}
}
