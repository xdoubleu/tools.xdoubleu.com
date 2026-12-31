package postgres

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
)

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

func pgInt(v *int) (pgtype.Int4, error) {
	if v == nil {
		return pgtype.Int4{}, nil //nolint:exhaustruct // null value
	}
	n, err := strconv.ParseInt(strconv.Itoa(*v), 10, 32)
	if err != nil {
		return pgtype.Int4{}, fmt.Errorf(
			"integer %d is outside the int32 range: %w", *v, err,
		)
	}
	return pgtype.Int4{
		Int32: int32(n), Valid: true,
	}, nil
}

func pgFloat(v *float64) pgtype.Float8 {
	if v == nil {
		return pgtype.Float8{} //nolint:exhaustruct // null value
	}
	return pgtype.Float8{Float64: *v, Valid: true}
}

func pgBool(v *bool) pgtype.Bool {
	if v == nil {
		return pgtype.Bool{} //nolint:exhaustruct // null value
	}
	return pgtype.Bool{Bool: *v, Valid: true}
}

func pgInt16(v int16) pgtype.Int2 {
	return pgtype.Int2{Int16: v, Valid: true}
}

func intPtrFromPg(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	out := int(v.Int32)
	return &out
}

func int16PtrFromPg(v pgtype.Int2) *int16 {
	if !v.Valid {
		return nil
	}
	out := v.Int16
	return &out
}

func floatPtrFromPg(v pgtype.Float8) *float64 {
	if !v.Valid {
		return nil
	}
	out := v.Float64
	return &out
}

func boolPtrFromPg(v pgtype.Bool) *bool {
	if !v.Valid {
		return nil
	}
	out := v.Bool
	return &out
}

func bookFromModel(m sqlc.BooksBook) *domain.Book {
	return &domain.Book{
		ID:             m.ID,
		Title:          m.Title,
		Authors:        m.Authors,
		ISBN13:         m.Isbn13,
		CoverURL:       m.CoverUrl,
		Description:    m.Description,
		PageCount:      intPtrFromPg(m.PageCount),
		SourceURL:      m.SourceUrl,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
		HasContent:     m.ContentHtml != nil && *m.ContentHtml != "",
		UniCatFound:    boolPtrFromPg(m.UnicatFound),
		HardcoverFound: boolPtrFromPg(m.HardcoverFound),
		LastResyncAt:   m.LastResyncAt,
		Series: toBookSeries(
			m.SeriesName,
			floatPtrFromPg(m.SeriesPosition),
			floatPtrFromPg(m.SeriesPositionEnd),
			intPtrFromPg(m.SeriesTotal),
		),
		MetadataSource: m.MetadataSource,
	}
}

func userBookFromModels(
	ub sqlc.BooksUserBook,
	b sqlc.BooksBook,
) (domain.UserBook, error) {
	out := domain.UserBook{ //nolint:exhaustruct // optional fields left zero
		ID:                ub.ID,
		UserID:            ub.UserID,
		BookID:            ub.BookID,
		Book:              bookFromModel(b),
		Status:            ub.Status,
		Tags:              ub.Tags,
		ShelfPositions:    map[string]int{},
		Rating:            int16PtrFromPg(ub.Rating),
		FinishedAt:        ub.FinishedAt,
		ProgressMode:      ub.ProgressMode,
		CurrentPage:       int(ub.CurrentPage),
		ProgressPercent:   int(ub.ProgressPercent),
		PhysicalPageCount: intPtrFromPg(ub.PhysicalPageCount),
		AddedAt:           ub.AddedAt,
		UpdatedAt:         ub.UpdatedAt,
	}

	if len(ub.ShelfPositions) > 0 {
		if err := json.Unmarshal(ub.ShelfPositions, &out.ShelfPositions); err != nil {
			return domain.UserBook{}, err
		}
	}

	return out, nil
}

func bookFileFromModel(m sqlc.BooksBookFile) *domain.BookFile {
	return &domain.BookFile{
		ID:               m.ID,
		BookID:           m.BookID,
		UserID:           m.UserID,
		Format:           m.Format,
		StorageKey:       m.StorageKey,
		SizeBytes:        m.SizeBytes,
		Checksum:         m.Checksum,
		OriginalFilename: m.OriginalFilename,
		Status:           m.Status,
		SourceFileID:     m.SourceFileID,
		ConverterVersion: m.ConverterVersion,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}

func readingStateFromModel(
	m sqlc.BooksBookReadingState,
) (*domain.BookReadingState, error) {
	out := &domain.BookReadingState{ //nolint:exhaustruct // JSON fields below
		UserID:    m.UserID,
		BookID:    m.BookID,
		Source:    m.Source,
		Percent:   int(m.Percent),
		Location:  m.Location,
		ReadAt:    m.ReadAt,
		UpdatedAt: m.UpdatedAt,
	}

	if len(m.KoboLocation) > 0 {
		var loc domain.KoboLocation
		if err := json.Unmarshal(m.KoboLocation, &loc); err != nil {
			return nil, err
		}
		out.KoboLocation = &loc
	}

	if len(m.Position) > 0 {
		var pos domain.ReadingPosition
		if err := json.Unmarshal(m.Position, &pos); err != nil {
			return nil, err
		}
		out.Position = &pos
	}

	return out, nil
}

func pgInt16Ptr(v *int16) pgtype.Int2 {
	if v == nil {
		return pgtype.Int2{} //nolint:exhaustruct // null value
	}
	return pgtype.Int2{Int16: *v, Valid: true}
}

func bookListFromRows[R any](
	rows []R,
	get func(R) sqlc.BooksBook,
) []domain.Book {
	var out []domain.Book
	for _, row := range rows {
		out = append(out, *bookFromModel(get(row)))
	}
	return out
}

func userBookListFromRows[R any](
	rows []R,
	get func(R) (sqlc.BooksUserBook, sqlc.BooksBook),
) ([]domain.UserBook, error) {
	var out []domain.UserBook
	for _, row := range rows {
		ub, b := get(row)
		converted, err := userBookFromModels(ub, b)
		if err != nil {
			return nil, err
		}
		out = append(out, converted)
	}
	return out, nil
}
