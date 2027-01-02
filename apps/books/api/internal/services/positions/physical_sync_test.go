//nolint:testpackage // testing the unexported physical service constructor
package positions

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/epubtest"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/objectstore"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/threading"
)

type fakePhysicalStore struct {
	mu      sync.Mutex
	copy    *domain.PhysicalCopy
	err     error
	updated *domain.PhysicalCopy
	pages   chan int
	states  []domain.BookReadingState
	filled  []domain.ReadingPosition
}

func (f *fakePhysicalStore) GetPhysicalCopy(
	context.Context, string, uuid.UUID,
) (*domain.PhysicalCopy, error) {
	if f.err != nil {
		return nil, f.err
	}
	c := *f.copy
	return &c, nil
}

func (f *fakePhysicalStore) UpdatePhysicalCopy(
	_ context.Context, _ string, _ uuid.UUID, c domain.PhysicalCopy,
) error {
	f.updated = &c
	return nil
}

func (f *fakePhysicalStore) SetCurrentPageIfLatest(
	_ context.Context, _ string, _ uuid.UUID, page int, _ time.Time,
) error {
	f.pages <- page
	return nil
}

func (f *fakePhysicalStore) UpsertIfNewer(
	_ context.Context, state domain.BookReadingState,
) (*time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states = append(f.states, state)
	now := time.Now()
	return &now, nil
}

func (f *fakePhysicalStore) SetPhysicalPosition(
	_ context.Context, _ string, _ uuid.UUID, _ time.Time,
	pos domain.ReadingPosition, _ int,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.filled = append(f.filled, pos)
	return nil
}

func (f *fakePhysicalStore) filledIn() []domain.ReadingPosition {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.ReadingPosition(nil), f.filled...)
}

func (f *fakePhysicalStore) written() []domain.BookReadingState {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.BookReadingState(nil), f.states...)
}

type physicalFixture struct {
	svc   *PhysicalService
	store *fakePhysicalStore
	blobs *countingStore
	files *fakeKEPUBFiles
}

func newPhysicalFixture(
	t *testing.T,
	epub []byte,
	budget time.Duration,
) *physicalFixture {
	t.Helper()
	blobs := &countingStore{
		FakeClient: objectstore.NewFake(), gets: atomic.Int32{}, gate: nil,
		panics: false,
	}
	require.NoError(t, blobs.Put(context.Background(), "epub", bytes.NewReader(epub),
		int64(len(epub)), "application/epub+zip"))
	files := &fakeKEPUBFiles{
		byFormat: map[string]*domain.BookFile{
			domain.FileFormatEPUB: {
				ID: uuid.New(), Format: domain.FileFormatEPUB, StorageKey: "epub",
				Status: domain.FileStatusReady,
			},
		},
		byID: map[uuid.UUID]*domain.BookFile{},
		err:  nil,
	}
	store := &fakePhysicalStore{
		mu: sync.Mutex{},
		copy: &domain.PhysicalCopy{
			PageCount: 99, TextStartPage: 1, Anchors: nil, Syncable: true,
		},
		err: nil, updated: nil, pages: make(chan int, 1), states: nil, filled: nil,
	}
	logger := slog.New(&logRecorder{mu: sync.Mutex{}, msgs: nil})
	positions := NewPositionService(logger, files, blobs, budget)
	return &physicalFixture{
		svc: NewPhysicalService(
			logger, threading.NewBackground(logger, 0), store, store, positions,
		),
		store: store, blobs: blobs, files: files,
	}
}

func TestPhysicalService_SyncPageWritesPhysicalState(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", false), time.Minute)
	readAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	require.NoError(t, f.svc.SyncPage(context.Background(), "u", uuid.New(), 1, readAt))
	states := f.store.written()
	require.Len(t, states, 1)
	st := states[0]
	assert.Equal(t, domain.ReadingSourcePhysical, st.Source)
	assert.Equal(t, &readAt, st.ReadAt)
	assert.Equal(t, &domain.ReadingPosition{
		Href: epubtest.PhysicalCh1Href, Offset: 0, Page: 0,
	}, st.Position)
	assert.Nil(t, st.KoboLocation)

	require.NoError(
		t,
		f.svc.SyncPage(context.Background(), "u", uuid.New(), 50, readAt),
	)
	assert.InDelta(t, 50, f.store.written()[1].Percent, 2)

	require.NoError(t, f.svc.SyncPage(context.Background(), "u", uuid.New(), 0, readAt))
	f.store.copy.Syncable = false
	require.NoError(t, f.svc.SyncPage(context.Background(), "u", uuid.New(), 5, readAt))
	f.store.copy.Syncable, f.store.copy.PageCount = true, 0
	require.NoError(t, f.svc.SyncPage(context.Background(), "u", uuid.New(), 5, readAt))
	assert.Len(t, f.store.written(), 2, "page 0, not owned physically, no page count")

	f.store.err = database.ErrResourceNotFound
	require.NoError(t, f.svc.SyncPage(context.Background(), "u", uuid.New(), 5, readAt))
	f.store.err = errors.New("db down")
	require.Error(t, f.svc.SyncPage(context.Background(), "u", uuid.New(), 5, readAt))
}

func TestPhysicalService_SyncPageFillsPositionInBackground(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", false), 10*time.Millisecond)
	f.blobs.gate = make(chan struct{})

	require.NoError(
		t,
		f.svc.SyncPage(context.Background(), "u", uuid.New(), 45, time.Now()),
	)
	states := f.store.written()
	require.Len(t, states, 1, "stored at once, so a pending follow can't win")
	assert.Nil(t, states[0].Position)
	assert.Equal(t, 45, states[0].Percent, "page 45 of 99")

	close(f.blobs.gate)
	require.Eventually(t, func() bool { return len(f.store.filledIn()) == 1 },
		5*time.Second, 10*time.Millisecond)
	assert.Equal(t, epubtest.PhysicalCh2Href, f.store.filledIn()[0].Href)
}

func TestPhysicalService_PendingWithoutPageCountWritesNothing(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", false), 10*time.Millisecond)
	f.blobs.gate = make(chan struct{})
	defer close(f.blobs.gate)
	f.store.copy.PageCount = 0

	require.NoError(
		t,
		f.svc.SyncPage(context.Background(), "u", uuid.New(), 3, time.Now()),
	)
	assert.Empty(t, f.store.written())
}

func TestPhysicalService_FollowDigitalSetsCurrentPage(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", true), time.Minute)
	// Chapter two's page 4 starts halfway through, after its epigraph and title.
	half := len(
		"Epigraph.Two",
	) + len(
		epubtest.PhysicalSentence(1, 1),
	)*epubtest.PhysicalSentences/2
	state := domain.BookReadingState{ //nolint:exhaustruct //only what's read
		UserID: "u",
		BookID: uuid.New(),
		Source: domain.ReadingSourceKobo,
		Position: &domain.ReadingPosition{
			Href:   epubtest.PhysicalCh2Href,
			Offset: half,
			Page:   0,
		},
	}

	f.svc.FollowDigital(context.Background(), state, time.Now())
	select {
	case page := <-f.store.pages:
		assert.Equal(t, 4, page)
	case <-time.After(5 * time.Second):
		t.Fatal("current_page wasn't set")
	}

	//nolint:exhaustruct // only what FollowDigital reads
	skips := []domain.BookReadingState{
		{Source: domain.ReadingSourcePhysical, Position: state.Position},
		{Source: domain.ReadingSourceWeb, Position: nil},
		{
			Source:   domain.ReadingSourceWeb,
			Position: &domain.ReadingPosition{Href: "", Offset: 0, Page: 3},
		},
	}
	for _, skip := range skips {
		f.svc.FollowDigital(context.Background(), skip, time.Now())
	}
	f.store.copy.Syncable = false
	f.svc.FollowDigital(context.Background(), state, time.Now())
	select {
	case page := <-f.store.pages:
		t.Fatalf("unexpected current_page %d", page)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestPhysicalService_LocateAndCopy(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", false), time.Minute)
	ctx := context.Background()
	at := domain.ReadingPosition{Href: epubtest.PhysicalCh1Href, Offset: 0, Page: 0}

	page, excerpt := f.svc.Locate(ctx, "u", uuid.New(), at)
	assert.Equal(t, 1, page)
	assert.Equal(t, "Chapter 1 sentence 01 is right here.", excerpt)
	page, _ = f.svc.Locate(ctx, "u", uuid.New(),
		domain.ReadingPosition{Href: "", Offset: 0, Page: 2})
	assert.Zero(t, page, "a PDF page isn't mapped")

	view, err := f.svc.Copy(ctx, "u", uuid.New())
	require.NoError(t, err)
	assert.True(t, view.Syncable)
	assert.False(t, view.HasPrintPages)
	require.Len(t, view.Chapters, 3)
	assert.Equal(t, PhysicalChapter{
		Title: "Chapter Two",
		Position: domain.ReadingPosition{
			Href:   epubtest.PhysicalCh2Href,
			Offset: 9,
			Page:   0,
		},
	}, view.Chapters[1])

	f.store.copy.Syncable = false
	view, err = f.svc.Copy(ctx, "u", uuid.New())
	require.NoError(t, err)
	assert.False(t, view.Syncable)
	page, _ = f.svc.Locate(ctx, "u", uuid.New(), at)
	assert.Zero(t, page)

	f.store.err = database.ErrResourceNotFound
	_, err = f.svc.Copy(ctx, "u", uuid.New())
	require.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestPhysicalService_NoUsableEPUB(t *testing.T) {
	f := newPhysicalFixture(t, []byte("not a zip"), time.Minute)
	ctx := context.Background()
	at := domain.ReadingPosition{Href: epubtest.PhysicalCh1Href, Offset: 0, Page: 0}

	page, _ := f.svc.Locate(ctx, "u", uuid.New(), at)
	assert.Zero(t, page, "a broken EPUB")
	_, _ = f.svc.Locate(ctx, "u", uuid.New(), at)
	assert.Equal(t, int32(1), f.blobs.gets.Load(), "cached as empty")

	f.files.byFormat[domain.FileFormatEPUB].Status = domain.FileStatusConverting
	view, err := f.svc.Copy(ctx, "u", uuid.New())
	require.NoError(t, err)
	assert.False(t, view.Syncable, "no ready EPUB")

	delete(f.files.byFormat, domain.FileFormatEPUB)
	view, _ = f.svc.Copy(ctx, "u", uuid.New())
	assert.False(t, view.Syncable)

	src := &domain.BookFile{ //nolint:exhaustruct //optional fields
		ID: uuid.New(), Format: domain.FileFormatPDF, StorageKey: "pdf",
		Status: domain.FileStatusReady,
	}
	f.files.byID[src.ID] = src
	//nolint:exhaustruct // optional fields
	f.files.byFormat[domain.FileFormatKEPUB] = &domain.BookFile{
		ID:           uuid.New(),
		Format:       domain.FileFormatKEPUB,
		StorageKey:   "kepub",
		Status:       domain.FileStatusReady,
		SourceFileID: &src.ID,
	}
	//nolint:exhaustruct // optional fields
	f.files.byFormat[domain.FileFormatEPUB] = &domain.BookFile{
		ID:         uuid.New(),
		Format:     domain.FileFormatEPUB,
		StorageKey: "epub",
		Status:     domain.FileStatusReady,
	}
	view, _ = f.svc.Copy(ctx, "u", uuid.New())
	assert.False(t, view.Syncable, "the Kobo reads a PDF-sourced KEPUB")

	f.files.err = errors.New("db down")
	view, _ = f.svc.Copy(ctx, "u", uuid.New())
	assert.False(t, view.Syncable)
}

func TestPhysicalService_DownloadFailureIsRetried(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", false), time.Minute)
	ctx := context.Background()
	data, _ := f.blobs.GetContent("epub")
	require.NoError(t, f.blobs.Delete(ctx, "epub"))

	view, err := f.svc.Copy(ctx, "u", uuid.New())
	require.NoError(t, err)
	assert.True(t, view.Syncable, "pending: there is an EPUB")
	assert.Empty(t, view.Chapters)

	f.blobs.PutAt("epub", data, time.Now())
	view, _ = f.svc.Copy(ctx, "u", uuid.New())
	assert.Len(t, view.Chapters, 3)
}

func TestPhysicalService_FailingDownloadStopsBeingPending(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", false), time.Minute)
	ctx := context.Background()
	require.NoError(t, f.blobs.Delete(ctx, "epub"))
	f.svc.positions.pendingGrace = 0

	view, _ := f.svc.Copy(ctx, "u", uuid.New())
	assert.True(t, view.Syncable, "first failure: pending")
	view, _ = f.svc.Copy(ctx, "u", uuid.New())
	assert.False(t, view.Syncable, "past the grace")
}

func TestPhysicalService_UpdateCopyValidates(t *testing.T) {
	f := newPhysicalFixture(t, epubtest.PhysicalEPUB("x", false), time.Minute)
	ctx := context.Background()
	ok := domain.PhysicalCopy{
		PageCount:     300,
		TextStartPage: 9,
		Syncable:      false,
		Anchors: []domain.PhysicalAnchor{
			{Page: 87, Href: epubtest.PhysicalCh2Href, Offset: 9},
		},
	}
	require.NoError(t, f.svc.UpdateCopy(ctx, "u", uuid.New(), ok))
	assert.Equal(t, &ok, f.store.updated)

	tooMany := make([]domain.PhysicalAnchor, maxPhysicalAnchors+1)
	anchor := func(page int, href string, offset int) []domain.PhysicalAnchor {
		return []domain.PhysicalAnchor{{Page: page, Href: href, Offset: offset}}
	}
	//nolint:exhaustruct // each case sets only what it breaks
	bads := []domain.PhysicalCopy{
		{PageCount: -1},
		{PageCount: 10, TextStartPage: 200_000},
		{Anchors: tooMany},
		{Anchors: anchor(0, "a", 0)},
		{Anchors: anchor(3, "", 0)},
		{Anchors: anchor(3, "a", -1)},
	}
	for _, bad := range bads {
		require.ErrorIs(t, f.svc.UpdateCopy(ctx, "u", uuid.New(), bad),
			ErrInvalidPhysicalCopy)
	}
}

// A PDF with labels wins over an EPUB that has no page-list.
func TestPhysicalService_PDFLabelsBeatEPUBWithoutPageList(t *testing.T) {
	f := newPDFFixture(t, labelledPDF(80,
		"<< /Nums [0 << /S /r >> 1 << /S /a >> 2 << /S /R >> 28 << /S /D >>] >>"))
	//nolint:exhaustruct // optional fields
	f.files.byFormat[domain.FileFormatEPUB] = &domain.BookFile{
		ID: uuid.New(), Format: domain.FileFormatEPUB, StorageKey: "epub",
		Status: domain.FileStatusReady,
	}
	require.NoError(t, f.blobs.Put(context.Background(), "epub",
		bytes.NewReader(epubtest.PhysicalEPUB("x", false)), 0, "application/epub+zip"))
	ctx := context.Background()
	id := uuid.New()

	require.NoError(t, f.svc.SyncPage(ctx, "u", id, 43, time.Now()))
	states := f.store.written()
	require.Len(t, states, 1)
	assert.Equal(t, &domain.ReadingPosition{Href: "", Offset: 0, Page: 71},
		states[0].Position)

	view, err := f.svc.Copy(ctx, "u", id)
	require.NoError(t, err)
	assert.True(t, view.HasPrintPages)
}
