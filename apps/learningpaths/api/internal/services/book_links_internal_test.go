package services

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	iapp "tools.xdoubleu.com/platform/api/app"
)

func externalBookPath() domain.LearningPath {
	//nolint:exhaustruct //fixture sets only the fields under test
	return domain.LearningPath{
		ID:    uuid.New(),
		Title: "Architecture",
		Modules: []domain.Module{{
			Title: "Week 1",
			Items: []domain.Item{{
				Type:        "read",
				Description: "Team Topologies",
				ExternalBook: &domain.ExternalBookRef{
					Provider: "hardcover", ProviderID: "9781942788812",
				},
			}},
		}},
	}
}

func TestCreate_ExternalBookAddedToLearnShelfAndLinked(t *testing.T) {
	bookID := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	//nolint:exhaustruct //unset fields are the fixture defaults
	bookLookup := &fakeBookLookup{ensureID: bookID, book: &domain.LinkedBook{}}
	svc := newTestService(store)
	svc.books = bookLookup

	created, err := svc.Create(t.Context(), "owner", externalBookPath())
	require.NoError(t, err)

	assert.Equal(t, []string{domain.LearnShelf}, bookLookup.ensureShelves)
	require.NotNil(t, created.Modules[0].Items[0].LinkedBookID)
	assert.Equal(t, bookID, *created.Modules[0].Items[0].LinkedBookID)
}

func TestCreate_LinkedBookIDWinsOverExternalBook(t *testing.T) {
	ownedID := uuid.New()
	lp := externalBookPath()
	lp.Modules[0].Items[0].LinkedBookID = &ownedID
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	//nolint:exhaustruct //unset fields are the fixture defaults
	bookLookup := &fakeBookLookup{book: &domain.LinkedBook{}}
	svc := newTestService(store)
	svc.books = bookLookup

	created, err := svc.Create(t.Context(), "owner", lp)
	require.NoError(t, err)

	assert.Empty(t, bookLookup.ensureShelves)
	assert.Equal(t, ownedID, *created.Modules[0].Items[0].LinkedBookID)
}

func TestCreate_UnresolvableExternalBookIs400(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)
	//nolint:exhaustruct //unset fields are the fixture defaults
	svc.books = &fakeBookLookup{ensureErr: ErrExternalBookNotFound}

	_, err := svc.Create(t.Context(), "owner", externalBookPath())

	var httpErr *iapp.HTTPError
	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusBadRequest, httpErr.Status)
	assert.Contains(t, httpErr.Message, "hardcover/9781942788812")
	assert.False(t, store.modulesReplaced)
}

func TestUpdate_ExternalBookInfraErrorPropagates(t *testing.T) {
	infraErr := errors.New("provider down")
	lp := newFixture()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: lp}
	svc := newTestService(store)
	//nolint:exhaustruct //unset fields are the fixture defaults
	svc.books = &fakeBookLookup{ensureErr: infraErr}
	update := externalBookPath()
	update.ID = lp.ID

	err := svc.Update(t.Context(), lp.UserID, update)
	require.ErrorIs(t, err, infraErr)
	assert.False(t, store.updated)
}

type failingReminders struct{ err error }

func (f failingReminders) SyncUser(context.Context, string) error { return f.err }

func (f failingReminders) ClearTasks(
	context.Context, string, []domain.Module,
) error {
	return f.err
}

func (f failingReminders) DeletePath(
	context.Context, string, *domain.LearningPath, []domain.Module,
) error {
	return f.err
}

func TestUpdate_ModuleLoadErrorSkipsRemindersButSucceeds(t *testing.T) {
	lp := newFixture()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: lp, getModulesErr: errors.New("db")}
	svc := newTestService(store)
	svc.reminders = failingReminders{err: errors.New("reminders down")}
	var logs bytes.Buffer
	svc.logger = slog.New(slog.NewTextHandler(&logs, nil))

	require.NoError(t, svc.Update(t.Context(), lp.UserID, *lp))
	assert.True(t, store.modulesReplaced)
	assert.Contains(t, logs.String(), "level=ERROR")
	assert.Contains(t, logs.String(), "reminders sync failed")
}

func TestUpdate_ReminderFailureDoesNotFailRequest(t *testing.T) {
	lp := newFixture()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: lp}
	svc := newTestService(store)
	svc.reminders = failingReminders{err: errors.New("reminders down")}
	require.NoError(t, svc.Update(t.Context(), lp.UserID, *lp))
	assert.True(t, store.modulesReplaced)
}
