package books_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/common/api/kit/database"
)

// addUniqueBook inserts a book with no ISBN so each call gets a distinct UUID
// across test runs (no upsert collision).
func addUniqueBook(t *testing.T) *domain.Book {
	t.Helper()
	book, err := testApp.TestSeeds().Repositories.Books.UpsertBook(
		context.Background(),
		domain.Book{ //nolint:exhaustruct //only required fields; no ISBN to avoid sharing
			Title:   fmt.Sprintf("unique-book-%s", uuid.NewString()),
			Authors: []string{"Test Author"},
		},
	)
	require.NoError(t, err)
	return book
}

func TestBookFilesRepo_Insert(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatEPUB,
		StorageKey: "users/test/books/abc/file.epub",
		SizeBytes:  1024,
		Status:     domain.FileStatusReady,
	}

	inserted, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		f,
	)
	require.NoError(t, err)
	require.NotNil(t, inserted)
	assert.Equal(t, f.BookID, inserted.BookID)
	assert.Equal(t, f.UserID, inserted.UserID)
	assert.Equal(t, domain.FileFormatEPUB, inserted.Format)
	assert.Equal(t, domain.FileStatusReady, inserted.Status)
	assert.NotEqual(t, uuid.Nil, inserted.ID)
}

func TestBookFilesRepo_GetByID_Found(t *testing.T) {
	book := addUniqueBook(t)

	chk := "sha256-abc"
	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatPDF,
		StorageKey: "users/test/books/abc/file.pdf",
		SizeBytes:  2048,
		Checksum:   &chk,
		Status:     domain.FileStatusReady,
	}

	inserted, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		f,
	)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.BookFiles.GetByID(
		context.Background(),
		inserted.ID,
	)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, inserted.ID, got.ID)
	assert.Equal(t, &chk, got.Checksum)
}

func TestBookFilesRepo_GetByID_NotFound(t *testing.T) {
	got, err := testApp.TestSeeds().Repositories.BookFiles.GetByID(
		context.Background(),
		uuid.New(),
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.Nil(t, got)
}

func TestBookFilesRepo_ListByBook(t *testing.T) {
	book := addUniqueBook(t)

	for _, format := range []string{domain.FileFormatPDF, domain.FileFormatEPUB} {
		f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
			BookID:     book.ID,
			UserID:     userID,
			Format:     format,
			StorageKey: "users/test/books/" + format + "/file." + format,
			SizeBytes:  512,
			Status:     domain.FileStatusReady,
		}
		_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
			context.Background(),
			f,
		)
		require.NoError(t, err)
	}

	files, err := testApp.TestSeeds().Repositories.BookFiles.ListByBook(
		context.Background(), userID, book.ID,
	)
	require.NoError(t, err)
	assert.Len(t, files, 2)
	for _, f := range files {
		assert.Equal(t, book.ID, f.BookID)
		assert.Equal(t, userID, f.UserID)
	}
}

func TestBookFilesRepo_ListByBook_Empty(t *testing.T) {
	book := addUniqueBook(t)

	files, err := testApp.TestSeeds().Repositories.BookFiles.ListByBook(
		context.Background(), userID, book.ID,
	)
	require.NoError(t, err)
	assert.Empty(t, files)
}

func TestBookFilesRepo_GetByBookAndFormat_Found(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatKEPUB,
		StorageKey: "users/test/books/kepub/file.kepub",
		SizeBytes:  4096,
		Status:     domain.FileStatusConverting,
	}

	inserted, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		f,
	)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.BookFiles.GetByBookAndFormat(
		context.Background(), userID, book.ID, domain.FileFormatKEPUB,
	)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, inserted.ID, got.ID)
	assert.Equal(t, domain.FileStatusConverting, got.Status)
}

func TestBookFilesRepo_GetByBookAndFormat_NotFound(t *testing.T) {
	got, err := testApp.TestSeeds().Repositories.BookFiles.GetByBookAndFormat(
		context.Background(), userID, uuid.New(), domain.FileFormatEPUB,
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.Nil(t, got)
}

func TestBookFilesRepo_UpdateStatus(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatKEPUB,
		StorageKey: "users/test/books/kepub/update.kepub",
		SizeBytes:  1024,
		Status:     domain.FileStatusConverting,
	}

	inserted, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		f,
	)
	require.NoError(t, err)

	err = testApp.TestSeeds().Repositories.BookFiles.UpdateStatus(
		context.Background(), inserted.ID, domain.FileStatusReady,
	)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.BookFiles.GetByID(
		context.Background(),
		inserted.ID,
	)
	require.NoError(t, err)
	assert.Equal(t, domain.FileStatusReady, got.Status)
}

func TestBookFilesRepo_Delete(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatPDF,
		StorageKey: "users/test/books/pdf/delete.pdf",
		SizeBytes:  256,
		Status:     domain.FileStatusReady,
	}

	inserted, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		f,
	)
	require.NoError(t, err)

	err = testApp.TestSeeds().Repositories.BookFiles.Delete(
		context.Background(),
		inserted.ID,
	)
	require.NoError(t, err)

	got, err := testApp.TestSeeds().Repositories.BookFiles.GetByID(
		context.Background(),
		inserted.ID,
	)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.Nil(t, got)
}

func TestBookFilesRepo_FilesByUser_PDFOnly(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatPDF,
		StorageKey: "users/test/books/pdf/formats.pdf",
		SizeBytes:  512,
		Status:     domain.FileStatusReady,
	}
	_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(context.Background(), f)
	require.NoError(t, err)

	result, err := testApp.TestSeeds().Repositories.BookFiles.FilesByUser(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.Contains(t, result[book.ID].Formats, domain.FileFormatPDF)
	assert.NotContains(t, result[book.ID].Formats, domain.FileFormatEPUB)
}

func TestBookFilesRepo_FilesByUser_EPUBOnly(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatEPUB,
		StorageKey: "users/test/books/epub/formats.epub",
		SizeBytes:  512,
		Status:     domain.FileStatusReady,
	}
	_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(context.Background(), f)
	require.NoError(t, err)

	result, err := testApp.TestSeeds().Repositories.BookFiles.FilesByUser(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.Contains(t, result[book.ID].Formats, domain.FileFormatEPUB)
	assert.NotContains(t, result[book.ID].Formats, domain.FileFormatPDF)
}

func TestBookFilesRepo_FilesByUser_BothFormats(t *testing.T) {
	book := addUniqueBook(t)

	for _, format := range []string{domain.FileFormatPDF, domain.FileFormatEPUB} {
		f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
			BookID:     book.ID,
			UserID:     userID,
			Format:     format,
			StorageKey: "users/test/books/" + format + "/both." + format,
			SizeBytes:  512,
			Status:     domain.FileStatusReady,
		}
		_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
			context.Background(),
			f,
		)
		require.NoError(t, err)
	}

	result, err := testApp.TestSeeds().Repositories.BookFiles.FilesByUser(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.ElementsMatch(
		t,
		[]string{domain.FileFormatEPUB, domain.FileFormatPDF},
		result[book.ID].Formats,
	)
}

func TestBookFilesRepo_FilesByUser_KEPUBExcluded(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatKEPUB,
		StorageKey: "users/test/books/kepub/excluded.kepub",
		SizeBytes:  512,
		Status:     domain.FileStatusReady,
	}
	inserted, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
		context.Background(),
		f,
	)
	require.NoError(t, err)

	result, err := testApp.TestSeeds().Repositories.BookFiles.FilesByUser(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.Empty(t, result[book.ID].Formats)
	assert.Equal(
		t,
		map[string]string{domain.FileFormatKEPUB: inserted.ID.String() + ":0"},
		result[book.ID].Versions,
	)
}

func TestBookFilesRepo_FilesByUser_NotReadyExcluded(t *testing.T) {
	book := addUniqueBook(t)

	f := domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
		BookID:     book.ID,
		UserID:     userID,
		Format:     domain.FileFormatEPUB,
		StorageKey: "users/test/books/epub/converting.epub",
		SizeBytes:  512,
		Status:     domain.FileStatusConverting,
	}
	_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(context.Background(), f)
	require.NoError(t, err)

	result, err := testApp.TestSeeds().Repositories.BookFiles.FilesByUser(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.Empty(t, result[book.ID].Formats)
	assert.Empty(t, result[book.ID].Versions)
}

// The version names the file GetBookFile serves (the oldest row per format)
// and changes when a conversion rewrites it.
func TestBookFilesRepo_FilesByUser_VersionsFollowServedFile(t *testing.T) {
	book := addUniqueBook(t)

	insert := func(format, key string) *domain.BookFile {
		f, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
			context.Background(),
			domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
				BookID:     book.ID,
				UserID:     userID,
				Format:     format,
				StorageKey: key,
				SizeBytes:  512,
				Status:     domain.FileStatusReady,
			},
		)
		require.NoError(t, err)
		return f
	}
	epub := insert(domain.FileFormatEPUB, "users/test/books/epub/v1.epub")
	insert(domain.FileFormatEPUB, "users/test/books/epub/v2.epub")
	kepub := insert(domain.FileFormatKEPUB, "users/test/books/kepub/v1.kepub")

	served, err := testApp.TestSeeds().Repositories.BookFiles.GetByBookAndFormat(
		context.Background(), userID, book.ID, domain.FileFormatEPUB,
	)
	require.NoError(t, err)
	require.Equal(t, epub.ID, served.ID)

	require.NoError(t, testApp.TestSeeds().Repositories.BookFiles.UpdateAfterConversion(
		context.Background(), kepub.ID, "users/test/books/kepub/v2.kepub", 600, 7,
	))

	result, err := testApp.TestSeeds().Repositories.BookFiles.FilesByUser(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.Equal(t, []string{domain.FileFormatEPUB}, result[book.ID].Formats)
	assert.Equal(t, map[string]string{
		domain.FileFormatEPUB:  epub.ID.String() + ":0",
		domain.FileFormatKEPUB: kepub.ID.String() + ":7",
	}, result[book.ID].Versions)
}

// A format with any ready file is listed, but only a ready served (oldest)
// file has a version.
func TestBookFilesRepo_FilesByUser_ServedFileNotReady(t *testing.T) {
	book := addUniqueBook(t)

	for _, status := range []string{domain.FileStatusConverting, domain.FileStatusReady} {
		_, err := testApp.TestSeeds().Repositories.BookFiles.Insert(
			context.Background(),
			domain.BookFile{ //nolint:exhaustruct //optional nullable fields omitted
				BookID:     book.ID,
				UserID:     userID,
				Format:     domain.FileFormatEPUB,
				StorageKey: "users/test/books/epub/" + status + ".epub",
				SizeBytes:  512,
				Status:     status,
			},
		)
		require.NoError(t, err)
	}

	result, err := testApp.TestSeeds().Repositories.BookFiles.FilesByUser(
		context.Background(),
		userID,
	)
	require.NoError(t, err)
	assert.Equal(t, []string{domain.FileFormatEPUB}, result[book.ID].Formats)
	assert.Empty(t, result[book.ID].Versions)
}
