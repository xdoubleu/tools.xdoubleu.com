//nolint:exhaustruct // sparse fixtures
package http_test

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/apps/learningpaths/api/internal/services"
	"tools.xdoubleu.com/kit/api/database"
)

//nolint:gochecknoglobals //needed for tests
var (
	book     = uuid.MustParse("11111111-1111-4111-8111-111111111111")
	feedItem = uuid.MustParse("22222222-2222-4222-8222-222222222222")
)

// elsewhere is what a test lets the app reach.
type elsewhere struct {
	books   *library
	feeds   *stream
	todoist *account
}

func (e elsewhere) ports() learningpaths.Elsewhere {
	ports := learningpaths.Elsewhere{}
	if e.books != nil {
		ports.Books = e.books
	}
	if e.feeds != nil {
		ports.Feeds = e.feeds
	}
	if e.todoist != nil {
		ports.Todoist = e.todoist
	}
	return ports
}

type library struct{ err error }

func (l *library) GetLibraryBook(
	_ context.Context, _ string, id uuid.UUID,
) (*domain.LinkedBook, error) {
	if l.err != nil || id != book {
		return nil, errors.Join(l.err, database.ErrResourceNotFound)
	}
	return &domain.LinkedBook{
		Title: "The book", Status: "to_read", ProgressPercent: 40, CoverURL: "",
	}, nil
}

func (l *library) EnsureLibraryBook(
	context.Context, string, string, string, string,
) (uuid.UUID, error) {
	return book, l.err
}

func (l *library) SearchBooks(
	_ context.Context, _, query string,
) ([]domain.LinkChoice, error) {
	return []domain.LinkChoice{{ID: book, Title: query}}, l.err
}

type stream struct{}

func (*stream) GetFeedItem(
	_ context.Context, _ string, id uuid.UUID,
) (*domain.LinkedFeedItem, error) {
	if id != feedItem {
		return nil, database.ErrResourceNotFound
	}
	return &domain.LinkedFeedItem{
		Title: "The article", SourceURL: "", Read: true, Bookmarked: false,
	}, nil
}

func (*stream) SearchFeedItems(
	context.Context, string, string,
) ([]domain.LinkChoice, error) {
	return []domain.LinkChoice{{ID: feedItem, Title: "The article"}}, nil
}

type account struct {
	status services.ConnectionStatus
	err    error
	synced int
}

func (a *account) Status(
	context.Context, string,
) (services.ConnectionStatus, error) {
	return a.status, a.err
}

func (a *account) AuthorizeURL(string) string { return "https://todoist.test/ok" }

func (a *account) Disconnect(context.Context, string) error {
	a.status.Connected = false
	return a.err
}

func (a *account) SyncUser(context.Context, string) error {
	a.synced++
	return nil
}

func (a *account) ClearTasks(context.Context, string, []domain.Module) error {
	return nil
}

func (a *account) DeletePath(
	context.Context, string, *domain.LearningPath, []domain.Module,
) error {
	return nil
}

func connectedSince(at time.Time) services.ConnectionStatus {
	return services.ConnectionStatus{
		Connected: true, ConnectedAt: at,
		NeedsReconnect: false, RequestedScope: "",
	}
}
