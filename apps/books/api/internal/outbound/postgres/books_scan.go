package postgres

import (
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

// bookColumns is the standalone column list for books.books selects. The order
// must match scanBook.
const bookColumns = `id, title, authors, isbn13, cover_url, description,
	page_count, source_url, created_at, updated_at,
	series_name, series_position, series_position_end, series_total,
	unicat_found, hardcover_found,
	last_resync_at, metadata_source,
	content_html IS NOT NULL AND content_html <> ''`

// userBookColumns is the joined column list for user_book selects. The order must
// match scanUserBookWithBook (user_book columns first, then the joined book).
const userBookColumns = `ub.id, ub.user_id, ub.book_id, ub.status, ub.tags,
	ub.shelf_positions, ub.rating, ub.finished_at, ub.progress_mode,
	ub.current_page, ub.progress_percent, ub.physical_page_count,
	ub.added_at, ub.updated_at,
	b.id, b.title, b.authors, b.isbn13, b.cover_url, b.description,
	b.page_count, b.source_url, b.created_at, b.updated_at,
	b.series_name, b.series_position, b.series_position_end, b.series_total,
	b.content_html IS NOT NULL AND b.content_html <> ''`

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// toBookSeries maps the nullable series columns; no name means no series.
func toBookSeries(
	name *string,
	position, positionEnd *float64,
	total *int,
) *domain.BookSeries {
	if name == nil || *name == "" {
		return nil
	}
	return &domain.BookSeries{
		Name: *name, Position: position, PositionEnd: positionEnd, Total: total,
	}
}

// seriesColumns flattens a book's series into its column values.
func seriesColumns(series *domain.BookSeries) (*string, *float64, *float64, *int) {
	if series == nil || series.Name == "" {
		return nil, nil, nil, nil
	}
	return &series.Name, series.Position, series.PositionEnd, series.Total
}

func scanBook(row pgx.Row) (*domain.Book, error) {
	var book domain.Book
	var seriesName *string
	var seriesPosition, seriesPositionEnd *float64
	var seriesTotal *int

	err := row.Scan(
		&book.ID,
		&book.Title,
		&book.Authors,
		&book.ISBN13,
		&book.CoverURL,
		&book.Description,
		&book.PageCount,
		&book.SourceURL,
		&book.CreatedAt,
		&book.UpdatedAt,
		&seriesName,
		&seriesPosition,
		&seriesPositionEnd,
		&seriesTotal,
		&book.UniCatFound,
		&book.HardcoverFound,
		&book.LastResyncAt,
		&book.MetadataSource,
		&book.HasContent,
	)
	if err != nil {
		return nil, err
	}

	book.Series = toBookSeries(
		seriesName,
		seriesPosition,
		seriesPositionEnd,
		seriesTotal,
	)
	return &book, nil
}

func scanUserBookWithBook(rows pgx.Rows) (domain.UserBook, error) {
	var ub domain.UserBook
	var book domain.Book
	var posJSON []byte
	var seriesName *string
	var seriesPosition, seriesPositionEnd *float64
	var seriesTotal *int

	err := rows.Scan(
		&ub.ID,
		&ub.UserID,
		&ub.BookID,
		&ub.Status,
		&ub.Tags,
		&posJSON,
		&ub.Rating,
		&ub.FinishedAt,
		&ub.ProgressMode,
		&ub.CurrentPage,
		&ub.ProgressPercent,
		&ub.PhysicalPageCount,
		&ub.AddedAt,
		&ub.UpdatedAt,
		&book.ID,
		&book.Title,
		&book.Authors,
		&book.ISBN13,
		&book.CoverURL,
		&book.Description,
		&book.PageCount,
		&book.SourceURL,
		&book.CreatedAt,
		&book.UpdatedAt,
		&seriesName,
		&seriesPosition,
		&seriesPositionEnd,
		&seriesTotal,
		&book.HasContent,
	)
	if err != nil {
		return domain.UserBook{}, err
	}
	book.Series = toBookSeries(
		seriesName,
		seriesPosition,
		seriesPositionEnd,
		seriesTotal,
	)

	ub.ShelfPositions = map[string]int{}
	if len(posJSON) > 0 {
		if jsonErr := json.Unmarshal(posJSON, &ub.ShelfPositions); jsonErr != nil {
			return domain.UserBook{}, jsonErr
		}
	}

	ub.Book = &book
	return ub, nil
}
