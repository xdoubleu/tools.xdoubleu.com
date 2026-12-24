package hardcover

import (
	"cmp"
	"context"
	"log/slog"
	"slices"

	"tools.xdoubleu.com/apps/books/api/internal/services"
)

// bookSeriesQuery is GetByISBN's series lookup: editions→book→book_series→
// series would exceed the depth limit of 3.
const bookSeriesQuery = `query BookSeries($id: Int!) {
  book_series(where: {book_id: {_eq: $id}}) {
    position
    series { name primary_books_count }
  }
}`

// seriesQuery picks the most complete unmerged series with the exact name.
const seriesQuery = `query SeriesByName($name: String!) {
  series(
    where: {name: {_eq: $name}, canonical_id: {_is_null: true}}
    order_by: {books_count: desc}
    limit: 1
  ) {
    id
    name
    primary_books_count
  }
}`

// seriesBooksQuery follows Hardcover's "books in a series" guide: one book per
// position, most-read first, skipping compilations and merged books. Rooted at
// book_series so the edition ISBN stays within the depth limit.
const seriesBooksQuery = `query SeriesBooks($id: Int!) {
  book_series(
    distinct_on: position
    order_by: [{position: asc}, {book: {users_count: desc}}]
    where: {
      series_id: {_eq: $id}
      compilation: {_eq: false}
      position: {_is_null: false}
      book: {canonical_id: {_is_null: true}}
    }
  ) {
    position
    book {
      id
      title
      pages
      description
      cached_image
      cached_contributors
      ` + editionsEnglish + ` {
        isbn_13
      }
      ` + editionsAny + ` {
        isbn_13
      }
    }
  }
}`

// GetSeries returns the series' volumes in position order.
func (c client) GetSeries(
	ctx context.Context,
	name string,
) (*services.HardcoverSeries, error) {
	var resp seriesResponse
	err := c.post(ctx, seriesQuery, map[string]any{"name": name}, &resp)
	if err != nil {
		return nil, err
	}
	if err = graphQLErr(resp.Errors); err != nil {
		return nil, err
	}
	if len(resp.Data.Series) == 0 {
		return nil, services.ErrNoHardcoverBook
	}
	rec := resp.Data.Series[0]

	var books bookSeriesResponse
	err = c.post(ctx, seriesBooksQuery, map[string]any{"id": rec.ID}, &books)
	if err != nil {
		return nil, err
	}
	if err = graphQLErr(books.Errors); err != nil {
		return nil, err
	}

	out := &services.HardcoverSeries{
		Name:  rec.Name,
		Total: positiveOrNil(rec.PrimaryBooksCount),
		Books: make([]services.HardcoverSeriesBook, 0, len(books.Data.BookSeries)),
	}
	for _, bs := range books.Data.BookSeries {
		if bs.Book == nil || bs.Position == nil {
			continue
		}
		out.Books = append(out.Books, services.HardcoverSeriesBook{
			Position: *bs.Position,
			Book:     bookToExternalBook(*bs.Book),
		})
	}
	return out, nil
}

// bookSeries looks up a book's series. Series data is optional, so a failure
// is logged rather than failing the lookup.
func (c client) bookSeries(
	ctx context.Context,
	bookID int,
) []services.HardcoverSeriesRef {
	var resp bookSeriesResponse
	err := c.post(ctx, bookSeriesQuery, map[string]any{"id": bookID}, &resp)
	if err == nil {
		err = graphQLErr(resp.Errors)
	}
	if err != nil {
		c.logger.WarnContext(ctx, "hardcover series lookup failed",
			slog.Int("bookID", bookID), slog.Any("error", err))
		return nil
	}
	return rankSeries(resp.Data.BookSeries)
}

// rankSeries chooses a book's series when it is in several: ordered entries
// first, then the fewest main volumes, since umbrella and reading-order lists
// ("Dune Universe (Chronological)") run larger than the story series. Unknown
// totals rank after known ones. It lists every named series, best pick first.
func rankSeries(entries []bookSeries) []services.HardcoverSeriesRef {
	valid := make([]bookSeries, 0, len(entries))
	for _, e := range entries {
		if e.Series != nil && e.Series.Name != "" {
			valid = append(valid, e)
		}
	}
	slices.SortStableFunc(valid, func(a, b bookSeries) int {
		if (a.Position != nil) != (b.Position != nil) {
			return boolRank(a.Position == nil) - boolRank(b.Position == nil)
		}
		ta, tb := derefInt(
			a.Series.PrimaryBooksCount,
		), derefInt(
			b.Series.PrimaryBooksCount,
		)
		if (ta > 0) != (tb > 0) {
			return boolRank(ta == 0) - boolRank(tb == 0)
		}
		return cmp.Compare(ta, tb)
	})
	out := make([]services.HardcoverSeriesRef, len(valid))
	for i, e := range valid {
		out[i] = services.HardcoverSeriesRef{
			Name:     e.Series.Name,
			Position: e.Position,
			Total:    positiveOrNil(e.Series.PrimaryBooksCount),
		}
	}
	return out
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}

func positiveOrNil(n *int) *int {
	if n == nil || *n <= 0 {
		return nil
	}
	return n
}

func derefInt(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}
