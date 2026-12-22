package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"tools.xdoubleu.com/apps/learningpaths/internal/mocks"
	"tools.xdoubleu.com/apps/learningpaths/internal/models"
	"tools.xdoubleu.com/apps/learningpaths/internal/todoist"
	iapp "tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/logging"
	"tools.xdoubleu.com/internal/platform/oauthconn"
)

// fakeLearningPathsStore is an in-memory store for every path role.
type fakeLearningPathsStore struct {
	lp     *models.LearningPath
	getErr error

	getModulesErr   error
	getResourcesErr error

	createErr           error
	updateErr           error
	replaceModulesErr   error
	replaceResourcesErr error

	updated             bool
	deleted             bool
	modulesReplaced     bool
	resourcesReplaced   bool
	progressRecorded    bool
	progressCompletedTo bool

	item       *models.ItemForTask
	getItemErr error

	// resources is returned by GetResources, for resource-link tests.
	resources []models.Resource

	// SyncPath fixtures: modules is returned by GetModules; getPathID is the
	// path a GetPathIDForItem returns; taskIDWrites records SetItemTodoistTaskID.
	modules      []models.Module
	getPathID    uuid.UUID
	getPathIDErr error
	taskIDWrites []string

	// projectIDWrites records SetTodoistProjectID.
	projectIDWrites []string

	// pausedWrites records SetPaused, which fails with setPausedErr.
	pausedWrites []bool
	setPausedErr error

	// SyncUser fixtures: paths (else lp alone) is ListForSync, failing with
	// listErr; modulesByPath overrides modules per path.
	paths         []*models.LearningPath
	modulesByPath map[uuid.UUID][]models.Module
	listErr       error
	// userProjectID is the shared project; its writes and SetTodoistSectionID
	// are recorded.
	userProjectID     string
	userProjectWrites []string
	sectionIDWrites   []string
}

func (f *fakeLearningPathsStore) ListForUser(
	_ context.Context, _ string, _, _ int32,
) ([]models.LearningPath, bool, error) {
	return nil, false, nil
}

func (f *fakeLearningPathsStore) GetByID(
	_ context.Context, _ uuid.UUID,
) (*models.LearningPath, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	cp := *f.lp
	return &cp, nil
}

func (f *fakeLearningPathsStore) GetModules(
	_ context.Context, id uuid.UUID,
) ([]models.Module, error) {
	if f.getModulesErr != nil {
		return nil, f.getModulesErr
	}
	if modules, ok := f.modulesByPath[id]; ok {
		return modules, nil
	}
	return f.modules, nil
}

func (f *fakeLearningPathsStore) ListForSync(
	_ context.Context, _ string,
) ([]models.LearningPath, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	paths := f.paths
	if paths == nil && f.lp != nil {
		paths = []*models.LearningPath{f.lp}
	}
	out := make([]models.LearningPath, len(paths))
	for i, lp := range paths {
		out[i] = *lp
	}
	return out, nil
}

func (f *fakeLearningPathsStore) SetTodoistSectionID(
	_ context.Context, _ uuid.UUID, sectionID string,
) error {
	f.sectionIDWrites = append(f.sectionIDWrites, sectionID)
	return nil
}

func (f *fakeLearningPathsStore) GetUserTodoistProjectID(
	_ context.Context, _ string,
) (string, error) {
	return f.userProjectID, nil
}

func (f *fakeLearningPathsStore) SetUserTodoistProjectID(
	_ context.Context, _, projectID string,
) error {
	f.userProjectID = projectID
	f.userProjectWrites = append(f.userProjectWrites, projectID)
	return nil
}

func (f *fakeLearningPathsStore) GetResources(
	_ context.Context, _ uuid.UUID,
) ([]models.Resource, error) {
	if f.getResourcesErr != nil {
		return nil, f.getResourcesErr
	}
	return f.resources, nil
}

func (f *fakeLearningPathsStore) Create(
	_ context.Context, lp models.LearningPath,
) (*models.LearningPath, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &lp, nil
}

func (f *fakeLearningPathsStore) Update(
	_ context.Context,
	_ models.LearningPath,
) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.updated = true
	return nil
}

func (f *fakeLearningPathsStore) Delete(
	_ context.Context,
	_ uuid.UUID,
	_ string,
) error {
	f.deleted = true
	return nil
}

func (f *fakeLearningPathsStore) ReplaceModules(
	_ context.Context, _ uuid.UUID, modules []models.Module,
) error {
	if f.replaceModulesErr != nil {
		return f.replaceModulesErr
	}
	f.modulesReplaced = true
	f.modules = modules
	return nil
}

func (f *fakeLearningPathsStore) ReplaceResources(
	_ context.Context, _ uuid.UUID, _ []models.Resource,
) error {
	if f.replaceResourcesErr != nil {
		return f.replaceResourcesErr
	}
	f.resourcesReplaced = true
	return nil
}

func (f *fakeLearningPathsStore) RecordItemProgress(
	_ context.Context, _ uuid.UUID, _ string, completed bool,
) error {
	f.progressRecorded = true
	f.progressCompletedTo = completed
	return nil
}

func (f *fakeLearningPathsStore) GetItemForUser(
	_ context.Context, _ uuid.UUID, _ string,
) (*models.ItemForTask, error) {
	if f.getItemErr != nil {
		return nil, f.getItemErr
	}
	return f.item, nil
}

func (f *fakeLearningPathsStore) GetPathIDForItem(
	_ context.Context, _ uuid.UUID, _ string,
) (uuid.UUID, error) {
	if f.getPathIDErr != nil {
		return uuid.UUID{}, f.getPathIDErr
	}
	return f.getPathID, nil
}

func (f *fakeLearningPathsStore) SetItemTodoistTaskID(
	_ context.Context, _ uuid.UUID, taskID string,
) error {
	f.taskIDWrites = append(f.taskIDWrites, taskID)
	return nil
}

func (f *fakeLearningPathsStore) SetTodoistProjectID(
	_ context.Context, _ uuid.UUID, projectID string,
) error {
	f.projectIDWrites = append(f.projectIDWrites, projectID)
	return nil
}

func (f *fakeLearningPathsStore) SetPaused(
	_ context.Context, _ uuid.UUID, _ string, paused bool,
) error {
	if f.setPausedErr != nil {
		return f.setPausedErr
	}
	f.pausedWrites = append(f.pausedWrites, paused)
	return nil
}

func newFixture() *models.LearningPath {
	//nolint:exhaustruct //only fields relevant to ownership scoping
	return &models.LearningPath{ID: uuid.New(), UserID: "owner"}
}

// newTestService builds a service with no books/feeds lookup; these tests use
// no linked resources (resource_links_test.go covers those). The Todoist
// service is a real one with a mock client and a not-connected fake store, so
// Create/RecordItemProgress can call SyncUser harmlessly against the fake.
func newTestService(store *fakeLearningPathsStore) *LearningPathService {
	//nolint:exhaustruct //endpoint URLs, not credentials
	conf := &oauth2.Config{ClientID: "id", ClientSecret: "secret"}
	todoistSvc := NewTodoistService(
		&fakeConnections{connected: false}, //nolint:exhaustruct // statusErr unused
		store,
		store,
		conf,
		oauthconn.NewStateStore(),
	)
	todoistSvc.newClient = func(oauthconn.TokenFunc) todoist.Client {
		return mocks.NewMockTodoistClient("task-x")
	}
	//nolint:exhaustruct //books/feeds intentionally nil, see doc comment above
	return &LearningPathService{
		logger: logging.NewNopLogger(), paths: store, progress: store,
		todoist: todoistSvc,
	}
}

// fakeBookLookup is an in-memory BookLookup for error-propagation tests.
// errAfterCall, when nonzero, makes the Nth call onward return genericErr,
// so Create's second lookup can fail while its validating first one passes.
type fakeBookLookup struct {
	calls        int
	errAfterCall int
	genericErr   error
	book         *models.LinkedBook

	// EnsureLibraryBook fixtures: ensureID is returned (or ensureErr), and
	// ensureShelves records each call's shelf.
	ensureID      uuid.UUID
	ensureErr     error
	ensureShelves []string
}

func (f *fakeBookLookup) EnsureLibraryBook(
	_ context.Context, _, _, _, shelf string,
) (uuid.UUID, error) {
	f.ensureShelves = append(f.ensureShelves, shelf)
	return f.ensureID, f.ensureErr
}

func (f *fakeBookLookup) GetLibraryBook(
	_ context.Context, _ string, _ uuid.UUID,
) (*models.LinkedBook, error) {
	f.calls++
	if f.errAfterCall != 0 && f.calls >= f.errAfterCall {
		return nil, f.genericErr
	}
	return f.book, nil
}

// fakeFeedItemLookup is the feeds-side counterpart to fakeBookLookup.
type fakeFeedItemLookup struct {
	calls        int
	errAfterCall int
	genericErr   error
	item         *models.LinkedFeedItem
}

func (f *fakeFeedItemLookup) GetFeedItem(
	_ context.Context, _ string, _ uuid.UUID,
) (*models.LinkedFeedItem, error) {
	f.calls++
	if f.errAfterCall != 0 && f.calls >= f.errAfterCall {
		return nil, f.genericErr
	}
	return f.item, nil
}

func TestGet_OwnerAllowed(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	lp, err := svc.Get(t.Context(), uuid.New(), "owner")
	require.NoError(t, err)
	assert.Equal(t, "owner", lp.UserID)
}

func TestGet_OtherUserNotFound(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	_, err := svc.Get(t.Context(), uuid.New(), "other")
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

func TestGet_PropagatesModulesError(t *testing.T) {
	modulesErr := errors.New("modules db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture(), getModulesErr: modulesErr}
	svc := newTestService(store)

	_, err := svc.Get(t.Context(), uuid.New(), "owner")
	assert.ErrorIs(t, err, modulesErr)
}

func TestGet_PropagatesResourcesError(t *testing.T) {
	resourcesErr := errors.New("resources db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture(), getResourcesErr: resourcesErr}
	svc := newTestService(store)

	_, err := svc.Get(t.Context(), uuid.New(), "owner")
	assert.ErrorIs(t, err, resourcesErr)
}

func TestUpdate_OtherUserNotFound(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	err := svc.Update(t.Context(), "other", *store.lp)
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.False(t, store.updated)
}

func TestUpdate_OwnerAllowed(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	err := svc.Update(t.Context(), "owner", *store.lp)
	require.NoError(t, err)
	assert.True(t, store.updated)
	assert.True(t, store.modulesReplaced)
	assert.True(t, store.resourcesReplaced)
}

func TestUpdate_PropagatesGetByIDError(t *testing.T) {
	getErr := errors.New("db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture(), getErr: getErr}
	svc := newTestService(store)

	err := svc.Update(t.Context(), "owner", *newFixture())
	assert.ErrorIs(t, err, getErr)
}

func TestUpdate_PropagatesUpdateError(t *testing.T) {
	updateErr := errors.New("update db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture(), updateErr: updateErr}
	svc := newTestService(store)

	err := svc.Update(t.Context(), "owner", *store.lp)
	assert.ErrorIs(t, err, updateErr)
}

func TestUpdate_PropagatesReplaceModulesError(t *testing.T) {
	replaceErr := errors.New("replace modules db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture(), replaceModulesErr: replaceErr}
	svc := newTestService(store)

	err := svc.Update(t.Context(), "owner", *store.lp)
	assert.ErrorIs(t, err, replaceErr)
}

func TestUpdate_PropagatesReplaceResourcesError(t *testing.T) {
	replaceErr := errors.New("replace resources db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture(), replaceResourcesErr: replaceErr}
	svc := newTestService(store)

	err := svc.Update(t.Context(), "owner", *store.lp)
	assert.ErrorIs(t, err, replaceErr)
}

func TestDelete_OtherUserNotFound(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	err := svc.Delete(t.Context(), uuid.New(), "other")
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
	assert.False(t, store.deleted)
}

func TestDelete_OwnerAllowed(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture()}
	svc := newTestService(store)

	err := svc.Delete(t.Context(), uuid.New(), "owner")
	require.NoError(t, err)
	assert.True(t, store.deleted)
}

func TestCreate_ScopesToUser(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{}
	svc := newTestService(store)

	//nolint:exhaustruct //other fields optional
	created, err := svc.Create(t.Context(), "member", models.LearningPath{
		Title: "New Path",
	})
	require.NoError(t, err)
	assert.Equal(t, "member", created.UserID)
	assert.True(t, store.modulesReplaced)
	assert.True(t, store.resourcesReplaced)
}

func TestCreate_PropagatesCreateError(t *testing.T) {
	createErr := errors.New("create db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{createErr: createErr}
	svc := newTestService(store)

	//nolint:exhaustruct //other fields optional
	_, err := svc.Create(t.Context(), "member", models.LearningPath{Title: "New Path"})
	assert.ErrorIs(t, err, createErr)
}

func TestCreate_PropagatesReplaceModulesError(t *testing.T) {
	replaceErr := errors.New("replace modules db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{replaceModulesErr: replaceErr}
	svc := newTestService(store)

	//nolint:exhaustruct //other fields optional
	_, err := svc.Create(t.Context(), "member", models.LearningPath{Title: "New Path"})
	assert.ErrorIs(t, err, replaceErr)
}

func TestCreate_PropagatesReplaceResourcesError(t *testing.T) {
	replaceErr := errors.New("replace resources db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{replaceResourcesErr: replaceErr}
	svc := newTestService(store)

	//nolint:exhaustruct //other fields optional
	_, err := svc.Create(t.Context(), "member", models.LearningPath{Title: "New Path"})
	assert.ErrorIs(t, err, replaceErr)
}

func TestGetByID_PropagatesError(t *testing.T) {
	getErr := errors.New("db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{lp: newFixture(), getErr: getErr}
	svc := newTestService(store)

	_, err := svc.Get(t.Context(), uuid.New(), "owner")
	assert.ErrorIs(t, err, getErr)
}

func TestRecordItemProgress_DelegatesToRepo(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{
		item: &models.ItemForTask{
			Item: models.Item{
				Description: "manual",
				//nolint:exhaustruct //only Description matters for the toggle
			},
		},
	}
	svc := newTestService(store)

	err := svc.RecordItemProgress(t.Context(), "owner", uuid.New(), true)
	require.NoError(t, err)
	assert.True(t, store.progressRecorded)
	assert.True(t, store.progressCompletedTo)
}

// TestRecordItemProgress_BookLinkedRejected: a book-linked item can't be
// manually toggled — the reading app owns its completion.
func TestRecordItemProgress_BookLinkedRejected(t *testing.T) {
	bookID := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{
		item: &models.ItemForTask{
			Item: models.Item{
				Description:  "automatic",
				LinkedBookID: &bookID,
				//nolint:exhaustruct //only Description/LinkedBookID matter
			},
		},
	}
	svc := newTestService(store)

	err := svc.RecordItemProgress(t.Context(), "owner", uuid.New(), true)
	require.Error(t, err)
	assert.False(t, store.progressRecorded)
}

// TestRecordItemProgress_PropagatesGetItemError: store lookup failure
// propagates.
func TestRecordItemProgress_PropagatesGetItemError(t *testing.T) {
	getItemErr := errors.New("get item db error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{getItemErr: getItemErr}
	svc := newTestService(store)

	err := svc.RecordItemProgress(t.Context(), "owner", uuid.New(), true)
	assert.ErrorIs(t, err, getItemErr)
}

// TestRecordItemProgress_NoSyncWhenIncomplete: only a completion flips the
// Todoist pipeline, so GetPathIDForItem is not consulted for un-completing.
func TestRecordItemProgress_NoSyncWhenIncomplete(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{
		item: &models.ItemForTask{
			Item: models.Item{Description: "manual"},
			//nolint:exhaustruct //only the non-book item matters
		},
	}
	svc := newTestService(store)

	require.NoError(t, svc.RecordItemProgress(t.Context(), "owner", uuid.New(), false))
	assert.False(t, store.progressCompletedTo)
}

func TestRecordItemProgress_PropagatesPathLookupError(t *testing.T) {
	lookupErr := errors.New("path lookup infra error")
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{
		item: &models.ItemForTask{
			Item: models.Item{Description: "manual"},
			//nolint:exhaustruct //only the non-book item matters
		},
		getPathIDErr: lookupErr,
	}
	svc := newTestService(store)

	err := svc.RecordItemProgress(t.Context(), "owner", uuid.New(), true)
	assert.ErrorIs(t, err, lookupErr)
}

// --- resource-link error propagation -------------------------------------
//
// An infrastructure failure from the books/feeds lookup must propagate as-is,
// not be swallowed or turned into a 400.

func TestGet_ResolveResourceLinks_PropagatesBookLookupError(t *testing.T) {
	lookupErr := errors.New("books lookup infra error")
	bookID := uuid.New()
	lp := newFixture()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{
		lp:        lp,
		resources: []models.Resource{{LinkedBookID: &bookID}},
	}
	//nolint:exhaustruct //feeds intentionally nil, unused on this path
	svc := &LearningPathService{
		paths: store, progress: store,
		books: &fakeBookLookup{genericErr: lookupErr, errAfterCall: 1},
	}

	_, err := svc.Get(t.Context(), lp.ID, lp.UserID)
	assert.ErrorIs(t, err, lookupErr)
}

func TestGet_ResolveResourceLinks_PropagatesFeedItemLookupError(t *testing.T) {
	lookupErr := errors.New("feeds lookup infra error")
	itemID := uuid.New()
	lp := newFixture()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{
		lp:        lp,
		resources: []models.Resource{{LinkedFeedItemID: &itemID}},
	}
	//nolint:exhaustruct //books intentionally nil, unused on this path
	svc := &LearningPathService{
		paths: store, progress: store,
		feeds: &fakeFeedItemLookup{genericErr: lookupErr, errAfterCall: 1},
	}

	_, err := svc.Get(t.Context(), lp.ID, lp.UserID)
	assert.ErrorIs(t, err, lookupErr)
}

func TestCreate_ValidateResourceLinks_PropagatesBookLookupError(t *testing.T) {
	lookupErr := errors.New("books lookup infra error")
	bookID := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{}
	//nolint:exhaustruct //feeds intentionally nil, unused on this path
	svc := &LearningPathService{
		paths: store, progress: store,
		books: &fakeBookLookup{genericErr: lookupErr, errAfterCall: 1},
	}

	//nolint:exhaustruct //other fields optional
	_, err := svc.Create(t.Context(), "member", models.LearningPath{
		Title:     "New Path",
		Resources: []models.Resource{{LinkedBookID: &bookID}},
	})
	assert.ErrorIs(t, err, lookupErr)
	assert.False(t, store.resourcesReplaced)
}

func TestCreate_ValidateResourceLinks_PropagatesFeedItemLookupError(t *testing.T) {
	lookupErr := errors.New("feeds lookup infra error")
	itemID := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{}
	//nolint:exhaustruct //books intentionally nil, unused on this path
	svc := &LearningPathService{
		paths: store, progress: store,
		feeds: &fakeFeedItemLookup{genericErr: lookupErr, errAfterCall: 1},
	}

	//nolint:exhaustruct //other fields optional
	_, err := svc.Create(t.Context(), "member", models.LearningPath{
		Title:     "New Path",
		Resources: []models.Resource{{LinkedFeedItemID: &itemID}},
	})
	assert.ErrorIs(t, err, lookupErr)
	assert.False(t, store.resourcesReplaced)
}

// TestCreate_ResolveResourceLinks_PropagatesBookLookupError covers Create's
// post-persist resolveResourceLinks lookup.
func TestCreate_ResolveResourceLinks_PropagatesBookLookupError(t *testing.T) {
	lookupErr := errors.New("books lookup infra error")
	bookID := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{}
	//nolint:exhaustruct //feeds intentionally nil, unused on this path
	svc := &LearningPathService{
		paths: store, progress: store,
		// Lets validateResourceLinks pass; only resolveResourceLinks errors.
		books: &fakeBookLookup{genericErr: lookupErr, errAfterCall: 2},
	}

	//nolint:exhaustruct //other fields optional
	_, err := svc.Create(t.Context(), "member", models.LearningPath{
		Title:     "New Path",
		Resources: []models.Resource{{LinkedBookID: &bookID}},
	})
	assert.ErrorIs(t, err, lookupErr)
	assert.True(t, store.resourcesReplaced)
}

//nolint:exhaustruct // sparse fixtures
func TestProgress_CountsItemsPerModule(t *testing.T) {
	bookID := uuid.New()
	done := models.Item{ID: uuid.New(), Completed: true}
	todo := models.Item{ID: uuid.New()}
	linked := models.Item{ID: uuid.New(), LinkedBookID: &bookID}
	m1, m2 := uuid.New(), uuid.New()
	lp := newFixture()
	//nolint:exhaustruct //unset fields are the fixture defaults
	store := &fakeLearningPathsStore{
		lp: lp,
		modules: []models.Module{
			{ID: m1, Title: "One", Items: []models.Item{done, todo}},
			{ID: m2, Title: "Two", Items: []models.Item{linked}},
		},
	}
	svc := newTestService(store)
	//nolint:exhaustruct //unset fields are the fixture defaults
	svc.books = &fakeBookLookup{book: &models.LinkedBook{ProgressPercent: 100}}

	p, err := svc.Progress(t.Context(), uuid.New(), lp.UserID)
	require.NoError(t, err)
	assert.Equal(t, lp.Title, p.Title)
	assert.Equal(t, int32(3), p.TotalItems)
	// A book at 100% completes its linked item.
	assert.Equal(t, int32(2), p.CompletedItems)
	require.Len(t, p.Modules, 2)
	assert.Equal(t, m1, p.Modules[0].ID)
	assert.Equal(t, int32(1), p.Modules[0].CompletedItems)
	assert.Equal(t, int32(1), p.Modules[1].CompletedItems)
}

//nolint:exhaustruct // sparse fixtures
func TestProgress_OtherUserNotFound(t *testing.T) {
	//nolint:exhaustruct //unset fields are the fixture defaults
	svc := newTestService(&fakeLearningPathsStore{lp: newFixture()})

	_, err := svc.Progress(t.Context(), uuid.New(), "other")
	assert.ErrorIs(t, err, database.ErrResourceNotFound)
}

//nolint:exhaustruct // sparse fixtures
func TestCreate_UnknownBookLinkIsBadRequest(t *testing.T) {
	bookID := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	svc := newTestService(&fakeLearningPathsStore{lp: newFixture()})
	svc.books = &fakeBookLookup{
		errAfterCall: 1, genericErr: database.ErrResourceNotFound,
	}

	_, err := svc.Create(t.Context(), "owner", models.LearningPath{
		Modules: []models.Module{{Items: []models.Item{{LinkedBookID: &bookID}}}},
	})
	var httpErr *iapp.HTTPError
	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusBadRequest, httpErr.Status)
}

//nolint:exhaustruct // sparse fixtures
func TestCreate_UnknownFeedLinkIsBadRequest(t *testing.T) {
	feedID := uuid.New()
	//nolint:exhaustruct //unset fields are the fixture defaults
	svc := newTestService(&fakeLearningPathsStore{lp: newFixture()})
	svc.feeds = &fakeFeedItemLookup{
		errAfterCall: 1, genericErr: database.ErrResourceNotFound,
	}

	_, err := svc.Create(t.Context(), "owner", models.LearningPath{
		Resources: []models.Resource{{LinkedFeedItemID: &feedID}},
	})
	var httpErr *iapp.HTTPError
	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusBadRequest, httpErr.Status)
}
