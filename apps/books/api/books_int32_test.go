package books_test

import (
	"context"
	"math"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

func TestBooksRepo_Int32BoundsRejected(t *testing.T) {
	ctx := context.Background()
	big := int(math.MaxInt32) + 1
	repo := testApp.TestSeeds().Repositories.Books

	_, err := repo.UpsertBook(ctx, domain.Book{ //nolint:exhaustruct // partial
		Title:     "Too Many Pages",
		PageCount: &big,
	})
	require.Error(t, err)

	_, err = repo.UpsertBook(ctx, domain.Book{ //nolint:exhaustruct // partial
		Title: "Too Many Volumes",
		Series: &domain.BookSeries{ //nolint:exhaustruct // partial
			Name:  "Saga",
			Total: &big,
		},
	})
	require.Error(t, err)

	err = repo.UpdateBookByID(ctx, domain.Book{ //nolint:exhaustruct // partial
		ID:        uuid.New(),
		PageCount: &big,
	})
	require.Error(t, err)

	err = repo.UpdateBookByID(ctx, domain.Book{ //nolint:exhaustruct // partial
		ID: uuid.New(),
		Series: &domain.BookSeries{ //nolint:exhaustruct // partial
			Name:  "Saga",
			Total: &big,
		},
	})
	require.Error(t, err)

	err = repo.BatchUpsert(
		ctx,
		userID,
		[]domain.Book{{ //nolint:exhaustruct // partial
			Title: "Batch Too Many Pages", PageCount: &big,
		}},
		[]domain.UserBook{{ //nolint:exhaustruct // partial
			UserID: userID,
		}},
	)
	require.Error(t, err)

	sourceURL := "https://example.test/int32-bounds/" + uuid.NewString()
	_, err = repo.UpsertBookBySourceURL(
		ctx,
		domain.Book{ //nolint:exhaustruct // partial
			Title: "Sourced Too Many Pages", PageCount: &big, SourceURL: &sourceURL,
		},
	)
	require.Error(t, err)

	err = repo.SetBookSeries(
		ctx,
		uuid.New(),
		&domain.BookSeries{ //nolint:exhaustruct // partial
			Name:  "Saga",
			Total: &big,
		},
	)
	require.Error(t, err)
}
