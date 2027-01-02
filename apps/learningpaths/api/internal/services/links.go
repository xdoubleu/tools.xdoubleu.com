package services

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	iapp "tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/kit/database"
)

// ErrAppUnavailable is what a lookup returns when its app can't be reached.
// What was linked before then stays as it is.
var ErrAppUnavailable = errors.New("app unavailable")

// BookSearch finds books to link in someone's own library.
type BookSearch interface {
	SearchBooks(
		ctx context.Context, userID, query string,
	) ([]domain.LinkChoice, error)
}

// FeedSearch finds items to link among someone's own feed items.
type FeedSearch interface {
	SearchFeedItems(
		ctx context.Context, userID, query string,
	) ([]domain.LinkChoice, error)
}

// absent reports whether a linked thing just isn't there to show.
func absent(err error) bool {
	return errors.Is(err, database.ErrResourceNotFound) ||
		errors.Is(err, ErrAppUnavailable)
}

// keptLinks gives the books and feed items a path links to already.
type keptLinks func() (map[uuid.UUID]bool, error)

func nothingKept() (map[uuid.UUID]bool, error) { return map[uuid.UUID]bool{}, nil }

func (s *LearningPathService) linksOf(
	ctx context.Context, pathID uuid.UUID,
) keptLinks {
	return func() (map[uuid.UUID]bool, error) {
		modules, err := s.repo.GetModules(ctx, pathID)
		if err != nil {
			return nil, err
		}
		resources, err := s.repo.GetResources(ctx, pathID)
		if err != nil {
			return nil, err
		}
		kept := map[uuid.UUID]bool{}
		keep := func(id *uuid.UUID) {
			if id != nil {
				kept[*id] = true
			}
		}
		for _, m := range modules {
			for _, it := range m.Items {
				keep(it.LinkedBookID)
			}
		}
		for _, r := range resources {
			keep(r.LinkedBookID)
			keep(r.LinkedFeedItemID)
		}
		return kept, nil
	}
}

// validateResourceLinks rejects any linked_book_id/linked_feed_item_id that
// doesn't resolve for userID before it is persisted. Resource links and
// book-linked item links are validated the same way; item feed links don't
// exist, so items only validate books.
func (s *LearningPathService) validateResourceLinks(
	ctx context.Context,
	userID string,
	lp domain.LearningPath,
	kept keptLinks,
) error {
	for _, m := range lp.Modules {
		for _, it := range m.Items {
			err := s.validateBookLink(ctx, userID, it.LinkedBookID, kept)
			if err != nil {
				return err
			}
		}
	}
	for _, r := range lp.Resources {
		if err := s.validateBookLink(ctx, userID, r.LinkedBookID, kept); err != nil {
			return err
		}
		if err := s.validateFeedLink(ctx, userID, r.LinkedFeedItemID, kept); err != nil {
			return err
		}
	}
	return nil
}

// validateBookLink returns nil when bookID is nil or resolves for userID,
// else a 400 (unknown) or the underlying error.
func (s *LearningPathService) validateBookLink(
	ctx context.Context,
	userID string,
	bookID *uuid.UUID,
	kept keptLinks,
) error {
	if bookID == nil {
		return nil
	}
	_, err := s.books.GetLibraryBook(ctx, userID, *bookID)
	return linkError(err, *bookID, kept,
		"linked_book_id does not resolve to a book in your library")
}

func (s *LearningPathService) validateFeedLink(
	ctx context.Context,
	userID string,
	itemID *uuid.UUID,
	kept keptLinks,
) error {
	if itemID == nil {
		return nil
	}
	_, err := s.feeds.GetFeedItem(ctx, userID, *itemID)
	return linkError(err, *itemID, kept,
		"linked_feed_item_id does not resolve to one of your feed items")
}

// linkError is what a looked-up link means for saving it. A link that can't be
// checked is only allowed when the path has it already.
func linkError(err error, id uuid.UUID, kept keptLinks, unknown string) error {
	if errors.Is(err, ErrAppUnavailable) {
		links, keptErr := kept()
		if keptErr != nil || links[id] {
			return keptErr
		}
		return iapp.NewBadRequestError(unknown)
	}
	if errors.Is(err, database.ErrResourceNotFound) {
		return iapp.NewBadRequestError(unknown)
	}
	return err
}
