package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

type fakeResync struct {
	started   []bool
	cancelled int
}

func (f *fakeResync) Start(force bool) { f.started = append(f.started, force) }
func (f *fakeResync) Cancel()          { f.cancelled++ }

// user is a person who opens books; as an admin they also manage the catalogue.
func user(role string) *shareddomain.User {
	apps := []string{"books"}
	if role == string(shareddomain.RoleAdmin) {
		apps = append(apps, "books_admin")
	}
	//nolint:exhaustruct // only fields under test
	return &shareddomain.User{ID: "u1", Role: shareddomain.Role(role), AppAccess: apps}
}

func TestRequireAdmin(t *testing.T) {
	require.ErrorIs(t, RequireAdmin(nil), ErrUnauthenticated)
	require.ErrorIs(
		t, RequireAdmin(user(string(shareddomain.RoleUser))), ErrAdminRequired,
	)
	//nolint:exhaustruct // only what decides on access
	admin := &shareddomain.User{Role: shareddomain.RoleAdmin}
	require.ErrorIs(t, RequireAdmin(admin), ErrAdminRequired)
	admin.AppAccess = []string{"books_admin"}
	require.NoError(t, RequireAdmin(admin))
}

func TestNormalizeISBN13(t *testing.T) {
	got, err := NormalizeISBN13("978-0 14-044911-2")
	require.NoError(t, err)
	assert.Equal(t, "9780140449112", got)

	_, err = NormalizeISBN13("12345")
	require.ErrorIs(t, err, ErrISBNLength)

	_, err = NormalizeISBN13("97801404491x2")
	require.ErrorIs(t, err, ErrISBNDigits)
}

func TestCatalog_RejectsNonAdminBeforeTouchingStorage(t *testing.T) {
	resync := new(fakeResync)
	// nil book and progress services: any admin-gated call reaching them panics.
	svc := NewCatalogService(nil, nil, nil, resync, nil)
	ctx := context.Background()
	member := user(string(shareddomain.RoleUser))
	id := uuid.New()

	_, err := svc.FindDuplicates(ctx, member)
	require.ErrorIs(t, err, ErrAdminRequired)
	//nolint:exhaustruct // only Winner needed
	_, err = svc.MergeBooks(ctx, member, MergeRequest{Winner: id})
	require.ErrorIs(t, err, ErrAdminRequired)
	require.ErrorIs(t, svc.StartResync(member, true), ErrAdminRequired)
	require.ErrorIs(t, svc.CancelResync(member), ErrAdminRequired)
	_, err = svc.ListResyncProposals(ctx, member)
	require.ErrorIs(t, err, ErrAdminRequired)
	require.ErrorIs(
		t,
		svc.ApplyResyncChoice(ctx, member, id, "unicat"),
		ErrAdminRequired,
	)
	_, err = svc.GetBookSources(ctx, member, id, "", "")
	require.ErrorIs(t, err, ErrAdminRequired)
	require.ErrorIs(
		t, svc.ApplyBookSource(ctx, member, id, "unicat", 0, "", ""), ErrAdminRequired,
	)
	require.ErrorIs(
		t,
		svc.SetBookISBN(ctx, member, id, "9780140449112"),
		ErrAdminRequired,
	)
	_, err = svc.UpdateBook(ctx, member, id, new(domain.Book), "")
	require.ErrorIs(t, err, ErrAdminRequired)
	_, err = svc.GetSourceStats(ctx, member)
	require.ErrorIs(t, err, ErrAdminRequired)
	_, err = svc.ListBooksInExactSources(ctx, member, nil)
	require.ErrorIs(t, err, ErrAdminRequired)

	_, err = svc.FindDuplicates(ctx, nil)
	require.ErrorIs(t, err, ErrUnauthenticated)
	assert.Empty(t, resync.started)
	assert.Zero(t, resync.cancelled)
}

func TestCatalog_ResyncControl(t *testing.T) {
	resync := new(fakeResync)
	svc := NewCatalogService(nil, nil, nil, resync, nil)
	admin := user(string(shareddomain.RoleAdmin))

	require.NoError(t, svc.StartResync(admin, true))
	require.NoError(t, svc.StartResync(admin, false))
	require.NoError(t, svc.CancelResync(admin))

	assert.Equal(t, []bool{true, false}, resync.started)
	assert.Equal(t, 1, resync.cancelled)
}

func TestCatalog_AdminEditValidation(t *testing.T) {
	svc := NewCatalogService(nil, nil, nil, new(fakeResync), nil)
	ctx := context.Background()
	admin := user(string(shareddomain.RoleAdmin))
	id := uuid.New()

	require.ErrorIs(t, svc.SetBookISBN(ctx, admin, id, "123"), ErrISBNLength)

	_, err := svc.UpdateBook(ctx, admin, id, nil, "")
	require.ErrorIs(t, err, ErrMetadataRequired)

	bad := "123"
	//nolint:exhaustruct // only ISBN13 needed
	withBadISBN := &domain.Book{ISBN13: &bad}
	_, err = svc.UpdateBook(ctx, admin, id, withBadISBN, "")
	require.ErrorIs(t, err, ErrISBNLength)
}
