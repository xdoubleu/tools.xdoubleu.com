//nolint:testpackage // testing unexported service helpers
package services

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/internal/models"
	"tools.xdoubleu.com/apps/books/pkg/objectstore"
	"tools.xdoubleu.com/apps/books/pkg/unicat"
	"tools.xdoubleu.com/internal/kit/logging"
)

// orderedUCClient only answers a query holding the wanted author spelling.
type orderedUCClient struct {
	fakeUCClient

	want    string
	qmu     sync.Mutex
	queries []string
}

func (o *orderedUCClient) Search(
	_ context.Context,
	query string,
) ([]unicat.ExternalBook, error) {
	o.qmu.Lock()
	o.queries = append(o.queries, query)
	o.qmu.Unlock()
	if query != o.want {
		return nil, nil
	}
	return []unicat.ExternalBook{
		{ //nolint:exhaustruct // partial
			Title:   "Mistborn",
			Authors: []string{"Brandon Sanderson"},
		},
	}, nil
}

func TestBuildSearchQueries(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{
		`intitle:"Mistborn" inauthor:"Brandon Sanderson"`,
		`intitle:"Mistborn" inauthor:"Sanderson Brandon"`,
		`intitle:"Mistborn" inauthor:"Sanderson, Brandon"`,
	}, buildSearchQueries("Mistborn", []string{"Brandon Sanderson"}))
	assert.Len(t, buildSearchQueries("Mistborn", []string{"Plato"}), 1)
	assert.Len(t, buildSearchQueries("Mistborn", nil), 1)
	assert.Len(t, buildSearchQueries("Mistborn", []string{"Sanderson, Brandon"}), 1)
}

func TestFetchBySearch_RetriesWithSwappedAuthorOrder(t *testing.T) {
	t.Parallel()

	for _, want := range []string{
		`intitle:"Mistborn" inauthor:"Sanderson Brandon"`,
		`intitle:"Mistborn" inauthor:"Sanderson, Brandon"`,
	} {
		uc := &orderedUCClient{want: want} //nolint:exhaustruct // partial
		svc := &BookService{               //nolint:exhaustruct // partial
			logger: logging.NewNopLogger(),
			uniCat: uc,
		}
		book := models.Book{ //nolint:exhaustruct // partial
			Title: "Mistborn", Authors: []string{"Brandon Sanderson"},
		}

		proposals, unresolved := svc.fetchBySearch(
			context.Background(), logging.NewNopLogger(), book, nil,
		)
		require.Len(t, proposals, 1, want)
		assert.Empty(t, unresolved)
		assert.Equal(t, "Mistborn", proposals[0].Title)
	}
}

func TestFetchBySearch_NoRetryAfterHit(t *testing.T) {
	t.Parallel()

	uc := &orderedUCClient{ //nolint:exhaustruct // partial
		want: `intitle:"Mistborn" inauthor:"Brandon Sanderson"`,
	}
	svc := &BookService{ //nolint:exhaustruct // partial
		logger: logging.NewNopLogger(),
		uniCat: uc,
	}
	book := models.Book{ //nolint:exhaustruct // partial
		Title:   "Mistborn",
		Authors: []string{"Brandon Sanderson"},
	}

	proposals, _ := svc.fetchBySearch(
		context.Background(), logging.NewNopLogger(), book, nil,
	)
	require.Len(t, proposals, 1)
	assert.Len(t, uc.queries, 1)
}

func TestTitleAuthorMatch_AuthorOrderInsensitive(t *testing.T) {
	t.Parallel()

	for _, got := range []string{
		"Brandon Sanderson", "Sanderson Brandon", "Sanderson, Brandon",
		"sanderson", "BRANDON SANDERSÓN",
	} {
		assert.True(
			t,
			titleAuthorMatch(
				"Mistborn",
				[]string{"Brandon Sanderson"},
				"Mistborn",
				[]string{got},
			),
			got,
		)
	}
	assert.False(
		t,
		titleAuthorMatch(
			"Mistborn",
			[]string{"Brandon Sanderson"},
			"Mistborn",
			[]string{"Terry Pratchett"},
		),
	)
	assert.False(t,
		titleAuthorMatch("Mistborn", []string{"Brandon Sanderson"}, "Mistborn", nil))
}

func TestSameAuthorSet_OrderInsensitive(t *testing.T) {
	t.Parallel()

	assert.True(
		t,
		sameAuthorSet([]string{"Brandon Sanderson"}, []string{"Sanderson, Brandon"}),
	)
	assert.False(
		t,
		sameAuthorSet([]string{"Brandon Sanderson"}, []string{"Brandon Smith"}),
	)
}

func TestWriteResyncResult_AuthorsAreFirstLast(t *testing.T) {
	t.Parallel()

	book := models.Book{ //nolint:exhaustruct // partial
		ID: uuid.New(), Authors: []string{"Brandon Sanderson"},
	}
	repo := &fakeBooksResync{} //nolint:exhaustruct // zero values fine
	svc := &BookService{       //nolint:exhaustruct // partial
		logger:      logging.NewNopLogger(),
		resync:      fakeResyncStores(repo),
		objectStore: objectstore.NewFake(),
	}

	err := svc.writeResyncResult(
		context.Background(), logging.NewNopLogger(), book,
		"", "", 0, "", "T", []string{
			"Sanderson Brandon", "Patton, Bruce", "Douglas Stone, Sheila Heen",
		}, "unicat",
	)
	require.NoError(t, err)
	require.Len(t, repo.refreshCalls, 1)
	assert.Equal(t,
		[]string{"Brandon Sanderson", "Bruce Patton", "Douglas Stone", "Sheila Heen"},
		repo.refreshCalls[0].authors,
	)
}
