package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type BookFilesRepository struct {
	db postgres.DB
}

func (r *BookFilesRepository) Insert(
	ctx context.Context,
	f domain.BookFile,
) (*domain.BookFile, error) {
	return insertBookFile(ctx, r.db, f)
}

// Replace deletes staleID and inserts f in one transaction, so readers see
// one row or the other, never neither. ErrBookFileReplaced when staleID no
// longer exists (a concurrent Replace won).
func (r *BookFilesRepository) Replace(
	ctx context.Context,
	staleID uuid.UUID,
	f domain.BookFile,
) (*domain.BookFile, error) {
	var row *domain.BookFile
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		affected, err := sqlc.New(tx).DeleteBookFileByID(ctx, staleID)
		if err != nil {
			return err
		}
		if affected == 0 {
			return domain.ErrBookFileReplaced
		}
		row, err = insertBookFile(ctx, tx, f)
		return err
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return row, nil
}

func insertBookFile(
	ctx context.Context,
	q sqlc.DBTX,
	f domain.BookFile,
) (*domain.BookFile, error) {
	row, err := sqlc.New(q).InsertBookFile(ctx, sqlc.InsertBookFileParams{
		BookID:           f.BookID,
		UserID:           f.UserID,
		Format:           f.Format,
		StorageKey:       f.StorageKey,
		SizeBytes:        f.SizeBytes,
		Checksum:         f.Checksum,
		OriginalFilename: f.OriginalFilename,
		Status:           f.Status,
		SourceFileID:     f.SourceFileID,
		ConverterVersion: f.ConverterVersion,
	})
	if err != nil {
		return nil, err
	}
	return bookFileFromModel(row), nil
}

func (r *BookFilesRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*domain.BookFile, error) {
	row, err := sqlc.New(r.db).GetBookFileByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, database.ErrResourceNotFound
		}
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFileFromModel(row.BooksBookFile), nil
}

func (r *BookFilesRepository) ListByBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) ([]domain.BookFile, error) {
	rows, err := sqlc.New(r.db).ListBookFilesByBook(
		ctx,
		sqlc.ListBookFilesByBookParams{UserID: userID, BookID: bookID},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var files []domain.BookFile
	for _, row := range rows {
		files = append(files, *bookFileFromModel(row.BooksBookFile))
	}
	return files, nil
}

func (r *BookFilesRepository) GetByBookAndFormat(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	format string,
) (*domain.BookFile, error) {
	row, err := sqlc.New(r.db).GetBookFileByBookAndFormat(
		ctx,
		sqlc.GetBookFileByBookAndFormatParams{
			UserID: userID, BookID: bookID, Format: format,
		},
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, database.ErrResourceNotFound
		}
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return bookFileFromModel(row.BooksBookFile), nil
}

func (r *BookFilesRepository) UpdateStatus(
	ctx context.Context,
	id uuid.UUID,
	status string,
) error {
	err := sqlc.New(r.db).UpdateBookFileStatus(
		ctx,
		sqlc.UpdateBookFileStatusParams{FileID: id, Status: status},
	)
	return postgres.PgxErrorToHTTPError(err)
}

func (r *BookFilesRepository) Delete(
	ctx context.Context,
	id uuid.UUID,
) error {
	err := sqlc.New(r.db).DeleteBookFile(ctx, id)
	return postgres.PgxErrorToHTTPError(err)
}

// AllStorageKeys returns every storage key referenced by any book file.
func (r *BookFilesRepository) AllStorageKeys(
	ctx context.Context,
) ([]string, error) {
	keys, err := sqlc.New(r.db).AllBookFileStorageKeys(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(keys) == 0 {
		return nil, nil
	}
	return keys, nil
}

// CopyFigureStats fills unanalysed rows from an analysed row sharing their
// blob (a deduplicated upload), returning the rows filled.
func (r *BookFilesRepository) CopyFigureStats(ctx context.Context) (int64, error) {
	affected, err := sqlc.New(r.db).CopyFigureStats(ctx)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return affected, nil
}

// ListUnanalysed returns up to limit ready PDF/EPUB blobs no row has analysed
// yet, newest first.
func (r *BookFilesRepository) ListUnanalysed(
	ctx context.Context,
	limit int,
) ([]domain.FigureAnalysisTarget, error) {
	rows, err := sqlc.New(r.db).ListUnanalysed(ctx, sqlc.ListUnanalysedParams{
		Status:     domain.FileStatusReady,
		FormatPdf:  domain.FileFormatPDF,
		FormatEpub: domain.FileFormatEPUB,
		LimitValue: int32(limit), //nolint:gosec // limit fits int32
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var targets []domain.FigureAnalysisTarget
	for _, row := range rows {
		targets = append(targets, domain.FigureAnalysisTarget{
			StorageKey: row.StorageKey, Format: row.Format,
		})
	}
	return targets, nil
}

// SetFigureStats records a blob's figure analysis on every row storing it.
func (r *BookFilesRepository) SetFigureStats(
	ctx context.Context,
	storageKey string,
	stats domain.FigureStats,
) error {
	err := sqlc.New(r.db).SetFigureStats(ctx, sqlc.SetFigureStatsParams{
		StorageKey: storageKey,
		FigureCount: pgtype.Int4{
			Int32: int32(stats.Figures), Valid: true, //nolint:gosec // fits int32
		},
		AnalysedPages: pgtype.Int4{
			Int32: int32(stats.Pages), Valid: true, //nolint:gosec // fits int32
		},
	})
	return postgres.PgxErrorToHTTPError(err)
}

// DeleteByUserBook removes a user's files for a single book.
func (r *BookFilesRepository) DeleteByUserBook(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
) (int64, error) {
	affected, err := sqlc.New(r.db).DeleteBookFilesByUserBook(
		ctx,
		sqlc.DeleteBookFilesByUserBookParams{UserID: userID, BookID: bookID},
	)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return affected, nil
}

func (r *BookFilesRepository) UpdateAfterConversion(
	ctx context.Context,
	id uuid.UUID,
	storageKey string,
	sizeBytes int64,
	converterVersion int16,
) error {
	err := sqlc.New(r.db).UpdateBookFileAfterConversion(
		ctx,
		sqlc.UpdateBookFileAfterConversionParams{
			FileID:           id,
			StorageKey:       storageKey,
			SizeBytes:        sizeBytes,
			Status:           domain.FileStatusReady,
			ConverterVersion: converterVersion,
		},
	)
	return postgres.PgxErrorToHTTPError(err)
}

// FindByChecksumGlobal returns any row with the checksum, or
// ErrResourceNotFound.
func (r *BookFilesRepository) FindByChecksumGlobal(
	ctx context.Context,
	checksum string,
) (*domain.BookFile, error) {
	row, err := sqlc.New(r.db).FindBookFileByChecksumGlobal(ctx, &checksum)
	if err != nil {
		return nil, postgresMapNotFound(err)
	}
	return bookFileFromModel(row.BooksBookFile), nil
}

// FindByChecksumForUser returns any of userID's rows with the checksum, or
// ErrResourceNotFound.
func (r *BookFilesRepository) FindByChecksumForUser(
	ctx context.Context,
	userID string,
	checksum string,
) (*domain.BookFile, error) {
	row, err := sqlc.New(r.db).FindBookFileByChecksumForUser(
		ctx,
		sqlc.FindBookFileByChecksumForUserParams{
			UserID: userID, Checksum: &checksum,
		},
	)
	if err != nil {
		return nil, postgresMapNotFound(err)
	}
	return bookFileFromModel(row.BooksBookFile), nil
}

// FindByStorageKeyGlobal returns any ready row with the key, for cross-user
// KEPUB reuse, or ErrResourceNotFound.
func (r *BookFilesRepository) FindByStorageKeyGlobal(
	ctx context.Context,
	storageKey string,
) (*domain.BookFile, error) {
	row, err := sqlc.New(r.db).FindBookFileByStorageKeyGlobal(ctx, storageKey)
	if err != nil {
		return nil, postgresMapNotFound(err)
	}
	return bookFileFromModel(row.BooksBookFile), nil
}

// CountByStorageKey counts rows referencing key; delete the R2 object only at 0.
func (r *BookFilesRepository) CountByStorageKey(
	ctx context.Context,
	storageKey string,
) (int64, error) {
	n, err := sqlc.New(r.db).CountBookFilesByStorageKey(ctx, storageKey)
	if err != nil {
		return 0, postgres.PgxErrorToHTTPError(err)
	}
	return n, nil
}

func (r *BookFilesRepository) FindByChecksum(
	ctx context.Context,
	userID string,
	bookID uuid.UUID,
	format string,
	checksum string,
) (*domain.BookFile, error) {
	row, err := sqlc.New(r.db).FindBookFileByChecksum(
		ctx,
		sqlc.FindBookFileByChecksumParams{
			UserID: userID, BookID: bookID, Format: format, Checksum: &checksum,
		},
	)
	if err != nil {
		return nil, postgresMapNotFound(err)
	}
	return bookFileFromModel(row.BooksBookFile), nil
}

func postgresMapNotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return database.ErrResourceNotFound
	}
	return postgres.PgxErrorToHTTPError(err)
}

// FilesByUser returns, per book, the sorted ready formats (pdf, epub; no
// kepub) and the version and figure analysis of each ready file
// GetByBookAndFormat serves.
func (r *BookFilesRepository) FilesByUser(
	ctx context.Context,
	userID string,
) (map[uuid.UUID]domain.LibraryFiles, error) {
	rows, err := sqlc.New(r.db).FindBookFilesByUser(ctx, userID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	result := make(map[uuid.UUID]domain.LibraryFiles)
	for _, row := range rows {
		files := result[row.BookID]
		if row.ServedReady {
			if files.Versions == nil {
				files.Versions = make(map[string]string)
			}
			files.Versions[row.Format] = fmt.Sprintf(
				"%s:%d", row.ID, row.ConverterVersion,
			)
			files = withFigures(
				files,
				row.Format,
				intPtrFromPg(row.FigureCount),
				intPtrFromPg(row.AnalysedPages),
			)
		}
		isOriginal := row.Format == domain.FileFormatPDF ||
			row.Format == domain.FileFormatEPUB
		if row.AnyReady && isOriginal {
			files.Formats = append(files.Formats, row.Format)
		}
		result[row.BookID] = files
	}

	return result, nil
}

// withFigures records an analysed file's figure stats; nil counts mean not
// analysed yet.
func withFigures(
	files domain.LibraryFiles, format string, figureCount, analysedPages *int,
) domain.LibraryFiles {
	if figureCount == nil || analysedPages == nil {
		return files
	}
	if files.Figures == nil {
		files.Figures = make(map[string]domain.FigureStats)
	}
	files.Figures[format] = domain.FigureStats{
		Figures: *figureCount, Pages: *analysedPages,
	}
	return files
}

// RepointAndDedup moves a user's files from fromBookID to toBookID, deleting
// exact (format, checksum) duplicates and returning their storage keys for R2
// cleanup.
func (r *BookFilesRepository) RepointAndDedup(
	ctx context.Context,
	userID string,
	fromBookID uuid.UUID,
	toBookID uuid.UUID,
) ([]string, error) {
	q := sqlc.New(r.db)
	keys, err := q.RepointAndDedupDelete(
		ctx,
		sqlc.RepointAndDedupDeleteParams{
			UserID: userID, FromBookID: fromBookID, ToBookID: toBookID,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	if len(keys) == 0 {
		keys = nil
	}

	err = q.RepointBookFiles(ctx, sqlc.RepointBookFilesParams{
		UserID: userID, FromBookID: fromBookID, ToBookID: toBookID,
	})
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	return keys, nil
}
