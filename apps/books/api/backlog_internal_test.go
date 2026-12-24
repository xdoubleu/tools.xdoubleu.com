package books

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

func TestBacklogItems(t *testing.T) {
	added := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	url := "https://example.com/a"
	id := uuid.New()
	//nolint:exhaustruct // only what backlogItems reads
	library := []domain.UserBook{
		{
			BookID: id, AddedAt: added,
			Book: &domain.Book{Title: "Dune", Authors: []string{"A", "B", "C"}},
		},
		{BookID: uuid.New(), Book: &domain.Book{Title: "Article", SourceURL: &url}},
		{BookID: uuid.New()},
	}

	items := backlogItems("books", library)

	require.Len(t, items, 1)
	assert.Equal(t, id.String(), items[0].ItemID)
	assert.Equal(t, "A, B", items[0].Creator)
	assert.Equal(t, added, items[0].AddedAt)
	assert.Equal(t, "books", items[0].App)
}
