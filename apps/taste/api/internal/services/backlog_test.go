package services_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
)

type fakeBacklog struct {
	name    string
	byOwner map[string][]consumption.BacklogItem
	err     error
}

func (f fakeBacklog) GetName() string { return f.name }

func (f fakeBacklog) ListBacklog(
	_ context.Context, userID string,
) ([]consumption.BacklogItem, error) {
	return f.byOwner[userID], f.err
}

type fakeFamily struct{ id uuid.UUID }

func (f fakeFamily) EnsureFamily(context.Context, string) (uuid.UUID, error) {
	return f.id, nil
}

func bi(
	domain consumption.Domain,
	title string,
	added time.Time,
) consumption.BacklogItem {
	//nolint:exhaustruct // only what the service reads
	return consumption.BacklogItem{Domain: domain, Title: title, AddedAt: added}
}

func TestBacklog_PersonalAndSharedMarked(t *testing.T) {
	fid := uuid.New()
	shared := consumption.SharedSubject(fid)
	d1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	svc := services.NewBacklogService([]services.BacklogSource{
		fakeBacklog{name: "books", byOwner: map[string][]consumption.BacklogItem{
			"u": {bi(consumption.DomainBooks, "Book", d1)},
		}, err: nil},
		fakeBacklog{name: "movies", byOwner: map[string][]consumption.BacklogItem{
			"u": {bi(consumption.DomainMovies, "Mine", d1)},
			shared: {
				bi(consumption.DomainMovies, "Ours", d2),
				bi(consumption.DomainSeries, "S", time.Time{}),
			},
		}, err: nil},
	}, fakeFamily{id: fid})
	sc := services.Scope{User: "u", Subject: "u", Access: all}

	items, more, err := svc.Backlog(t.Context(), sc, "", 0, 0)
	require.NoError(t, err)
	assert.False(t, more)
	require.Len(t, items, 4)
	assert.Equal(t, "Ours", items[0].Title)
	assert.Equal(t, consumption.SourceShared, items[0].Source)
	assert.Equal(t, "S", items[3].Title, "undated last")

	items, _, err = svc.Backlog(t.Context(), sc, consumption.DomainMovies, 0, 0)
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, consumption.SourceShared, items[0].Source)
}

func TestBacklog_SharedScopeReadsOnlyShared(t *testing.T) {
	fid := uuid.New()
	shared := consumption.SharedSubject(fid)
	svc := services.NewBacklogService([]services.BacklogSource{
		fakeBacklog{name: "movies", byOwner: map[string][]consumption.BacklogItem{
			"u":    {bi(consumption.DomainMovies, "Mine", time.Time{})},
			shared: {bi(consumption.DomainMovies, "Ours", time.Time{})},
		}, err: nil},
		fakeBacklog{name: "books", byOwner: nil, err: errors.New("never called")},
	}, fakeFamily{id: fid})
	sc := services.Scope{
		User: "u", Subject: shared,
		Access: func(app string) bool { return app == services.SharedApp },
	}

	items, _, err := svc.Backlog(t.Context(), sc, "", 0, 0)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "Ours", items[0].Title)
}

func TestBacklog_Pages(t *testing.T) {
	var many []consumption.BacklogItem
	for i := range 130 {
		title := fmt.Sprintf("book %03d", i)
		many = append(many, bi(consumption.DomainBooks, title, time.Time{}))
	}
	svc := services.NewBacklogService([]services.BacklogSource{
		fakeBacklog{
			name:    "books",
			byOwner: map[string][]consumption.BacklogItem{"u": many},
			err:     nil,
		},
	}, fakeFamily{id: uuid.New()})
	sc := services.Scope{User: "u", Subject: "u", Access: all}

	seen := 0
	for offset := int32(0); ; {
		page, more, err := svc.Backlog(t.Context(), sc, "", 50, offset)
		require.NoError(t, err)
		seen += len(page)
		offset += int32(len(page))
		if !more {
			break
		}
	}
	assert.Equal(t, 130, seen)
}

func TestBacklog_Errors(t *testing.T) {
	svc := services.NewBacklogService([]services.BacklogSource{
		fakeBacklog{name: "books", byOwner: nil, err: errors.New("boom")},
	}, fakeFamily{id: uuid.New()})
	sc := services.Scope{User: "u", Subject: "u", Access: all}

	_, _, err := svc.Backlog(t.Context(), sc, "", 0, 0)
	require.ErrorContains(t, err, "books: boom")
	_, _, err = svc.Backlog(t.Context(), sc, "nope", 0, 0)
	require.Error(t, err)
	_, _, err = svc.Backlog(t.Context(), sc, "", 0, -1)
	require.Error(t, err)
}

func TestBacklog_OwnedReadsOneSubjectInAccessibleApps(t *testing.T) {
	shared := consumption.SharedSubject(uuid.New())
	svc := services.NewBacklogService([]services.BacklogSource{
		fakeBacklog{name: "movies", byOwner: map[string][]consumption.BacklogItem{
			"u":    {bi(consumption.DomainMovies, "Mine", time.Time{})},
			shared: {bi(consumption.DomainMovies, "Ours", time.Time{})},
		}, err: nil},
		fakeBacklog{name: "books", byOwner: nil, err: errors.New("never called")},
	}, fakeFamily{id: uuid.New()})
	onlyMovies := func(app string) bool { return app == "movies" }

	items, err := svc.Owned(t.Context(), "u", onlyMovies)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, "Mine", items[0].Title)
	assert.Empty(t, items[0].Source)

	items, err = svc.Owned(t.Context(), shared, onlyMovies)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, consumption.SourceShared, items[0].Source)

	_, err = svc.Owned(t.Context(), "u", all)
	require.ErrorContains(t, err, "books: never called")
}
