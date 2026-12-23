package services

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

// repoInput builds a RepoInput that passes validation, then lets mod edit it.
func repoInput(mod func(*RepoInput)) RepoInput {
	in := RepoInput{
		Owner:             "octo",
		Name:              "repo",
		DefaultBranch:     "main",
		TimeLimitMinutes:  60,
		AutoPickup:        false,
		RequireReview:     false,
		SentryProjects:    nil,
		RedPRLabel:        "",
		RedPRBranchPrefix: "",
	}
	mod(&in)
	return in
}

func TestValidBranch(t *testing.T) {
	for _, ok := range []string{"main", "release/1.2", "feat_x-1", "a.b", "a.lockx"} {
		assert.True(t, validBranch(ok), ok)
	}
	for _, bad := range []string{
		"", "-x", "--upload-pack=x", "/a", "a/", "a..b", "a//b", "a b", "a~b", "a:b",
		".hidden", "a/.b", "a.lock", "feature/x.lock", "foo.", "@",
		strings.Repeat("a", maxBranchLen+1),
	} {
		assert.False(t, validBranch(bad), bad)
	}
	assert.True(t, validBranch(strings.Repeat("a", maxBranchLen)))
}

func TestNormaliseRepoOwnerAndName(t *testing.T) {
	_, err := normaliseRepo(repoInput(func(*RepoInput) {}))
	require.NoError(t, err)

	for name, mod := range map[string]func(*RepoInput){
		"empty owner":    func(r *RepoInput) { r.Owner = "" },
		"owner slash":    func(r *RepoInput) { r.Owner = "a/b" },
		"owner dash":     func(r *RepoInput) { r.Owner = "-a" },
		"owner too long": func(r *RepoInput) { r.Owner = strings.Repeat("a", 40) },
		"empty name":     func(r *RepoInput) { r.Name = "" },
		"dot name":       func(r *RepoInput) { r.Name = "." },
		"dotdot name":    func(r *RepoInput) { r.Name = ".." },
		"name space":     func(r *RepoInput) { r.Name = "a b" },
		"name too long":  func(r *RepoInput) { r.Name = strings.Repeat("a", 101) },
	} {
		_, err = normaliseRepo(repoInput(mod))
		assert.Equal(t, http.StatusBadRequest, status(t, err), name)
	}

	_, err = normaliseRepo(repoInput(func(r *RepoInput) {
		r.Owner = strings.Repeat("a", 39)
		r.Name = strings.Repeat("b", 100)
	}))
	assert.NoError(t, err, "limits are inclusive")
}

func TestNormaliseRepoTrimsAndDefaults(t *testing.T) {
	got, err := normaliseRepo(repoInput(func(r *RepoInput) {
		r.Owner = " octo "
		r.Name = " repo "
		r.DefaultBranch = ""
		r.TimeLimitMinutes = 0
	}))
	require.NoError(t, err)
	assert.Equal(t, "octo", got.Owner)
	assert.Equal(t, "repo", got.Name)
	assert.Equal(t, "main", got.DefaultBranch)
	assert.Equal(t, defaultTimeLimit, got.TimeLimitMinutes)

	got, err = normaliseRepo(repoInput(func(r *RepoInput) { r.DefaultBranch = " dev " }))
	require.NoError(t, err)
	assert.Equal(t, "dev", got.DefaultBranch)
}

func TestNormaliseRepoBounds(t *testing.T) {
	ok := func(mod func(*RepoInput)) {
		t.Helper()
		_, err := normaliseRepo(repoInput(mod))
		assert.NoError(t, err)
	}
	bad := func(mod func(*RepoInput)) {
		t.Helper()
		_, err := normaliseRepo(repoInput(mod))
		assert.Equal(t, http.StatusBadRequest, status(t, err))
	}

	ok(func(r *RepoInput) { r.TimeLimitMinutes = minTimeLimit })
	ok(func(r *RepoInput) { r.TimeLimitMinutes = maxTimeLimit })
	bad(func(r *RepoInput) { r.TimeLimitMinutes = -1 })
	bad(func(r *RepoInput) { r.TimeLimitMinutes = maxTimeLimit + 1 })

	bad(func(r *RepoInput) { r.DefaultBranch = "-x" })
}

func TestUpdateRequiresEverySetting(t *testing.T) {
	svc := &RepoService{repo: nil, github: nil}
	for name, mod := range map[string]func(*RepoInput){
		"no branch":     func(r *RepoInput) { r.DefaultBranch = "  " },
		"no time limit": func(r *RepoInput) { r.TimeLimitMinutes = 0 },
	} {
		_, err := svc.Update(
			context.Background(),
			domain.Actor{Kind: domain.ActorHuman, ID: "x", Browser: true, Admin: true, Via: ""},
			uuid.New(), repoInput(mod))
		assert.Equal(t, http.StatusBadRequest, status(t, err), name)
	}
}

func TestNormaliseRepoSignalSettings(t *testing.T) {
	got, err := normaliseRepo(repoInput(func(r *RepoInput) {
		r.SentryProjects = []string{" check-in ", "", "check-in", "web"}
		r.RedPRLabel = " deps "
		r.RedPRBranchPrefix = " agent/ "
	}))
	require.NoError(t, err)
	assert.Equal(t, []string{"check-in", "web"}, got.SentryProjects)
	assert.Equal(t, "deps", got.RedPRLabel)
	assert.Equal(t, "agent/", got.RedPRBranchPrefix)

	for name, mod := range map[string]func(*RepoInput){
		"sentry slug upper": func(r *RepoInput) {
			r.SentryProjects = []string{"ok", "Check-In"}
		},
		"sentry slug space": func(r *RepoInput) { r.SentryProjects = []string{"a b"} },
		"sentry slug dash":  func(r *RepoInput) { r.SentryProjects = []string{"-a"} },
		"label too long": func(r *RepoInput) {
			r.RedPRLabel = strings.Repeat("a", maxRepoLabelLen+1)
		},
		"prefix has space": func(r *RepoInput) { r.RedPRBranchPrefix = "a b/" },
		"prefix has tilde": func(r *RepoInput) { r.RedPRBranchPrefix = "a~/" },
		"prefix too long": func(r *RepoInput) {
			r.RedPRBranchPrefix = strings.Repeat("a", maxBranchLen+1)
		},
	} {
		_, err = normaliseRepo(repoInput(mod))
		assert.Equal(t, http.StatusBadRequest, status(t, err), name)
	}

	_, err = normaliseRepo(repoInput(func(r *RepoInput) {
		r.Owner = strings.Repeat("a", 39)
		r.Name = strings.Repeat("b", 100)
	}))
	assert.NoError(t, err, "limits are inclusive")
}

func TestCheckModel(t *testing.T) {
	for _, model := range []string{
		"vendor/model", "vendor/model:free", "~deepseek/deepseek-flash-latest",
	} {
		assert.NoError(t, checkModel(domain.HarnessOpenCode, model), model)
	}
	for _, model := range []string{
		"", "~", "~/model", "vendor/", "no slash", "-x/model",
		strings.Repeat("a", maxModelLen+1) + "/b",
	} {
		assert.Equal(t, http.StatusBadRequest,
			status(t, checkModel(domain.HarnessOpenCode, model)), model)
	}

	assert.NoError(t, checkModel(domain.HarnessClaudeCode, ""))
	assert.Equal(t, http.StatusBadRequest,
		status(t, checkModel(domain.HarnessClaudeCode, "vendor/model")))
}

func TestRepoSettingsNeedABrowserSession(t *testing.T) {
	svc := &RepoService{repo: nil, github: nil}
	bearer := domain.Actor{
		Kind: domain.ActorHuman, ID: "x", Browser: false, Admin: true, Via: "",
	}
	in := repoInput(func(*RepoInput) {})

	_, err := svc.Create(context.Background(), bearer, in)
	assert.Equal(t, http.StatusForbidden, status(t, err))
	_, err = svc.Update(context.Background(), bearer, uuid.New(), in)
	assert.Equal(t, http.StatusForbidden, status(t, err))
}

// hashRepos keeps one repo's alert secret hash.
type hashRepos struct {
	RepoStore
	repo domain.Repo
}

func newHashRepos(repo domain.Repo) *hashRepos {
	return &hashRepos{RepoStore: nil, repo: repo}
}

func (r *hashRepos) Get(context.Context, uuid.UUID) (*domain.Repo, error) {
	repo := r.repo
	return &repo, nil
}

func (r *hashRepos) SetAlertSecretHash(
	_ context.Context, _ uuid.UUID, hash string,
) (*domain.Repo, error) {
	r.repo.AlertSecretHash = hash
	return &r.repo, nil
}

func TestTheAlertSecretIsShownOnceAndOnlyItsHashIsKept(t *testing.T) {
	store := newHashRepos(domain.Repo{}) //nolint:exhaustruct // test
	svc := NewRepoService(store)
	ctx := context.Background()
	id := uuid.New()

	//nolint:exhaustruct // test
	_, err := svc.RegenerateAlertSecret(ctx, domain.Actor{}, id)
	require.ErrorIs(t, err, ErrForbidden)

	browser := domain.Actor{Browser: true} //nolint:exhaustruct // test
	secret, err := svc.RegenerateAlertSecret(ctx, browser, id)
	require.NoError(t, err)
	assert.NotEqual(t, secret, store.repo.AlertSecretHash)
	assert.Equal(t, hashSecret(secret), store.repo.AlertSecretHash)

	assert.True(t, svc.AlertSecretValid(ctx, id, secret))
	assert.False(t, svc.AlertSecretValid(ctx, id, secret+"x"))
	assert.False(t, svc.AlertSecretValid(ctx, id, ""))

	again, err := svc.RegenerateAlertSecret(ctx, browser, id)
	require.NoError(t, err)
	assert.NotEqual(t, secret, again)
	assert.False(t, svc.AlertSecretValid(ctx, id, secret))
}

func TestARepoWithoutAnActiveSecretNeverMatches(t *testing.T) {
	ctx := context.Background()
	none := NewRepoService(newHashRepos(domain.Repo{})) //nolint:exhaustruct // test
	assert.False(t, none.AlertSecretValid(ctx, uuid.New(), ""))
	assert.False(t, none.AlertSecretValid(ctx, uuid.New(), "x"))

	at := time.Now()
	//nolint:exhaustruct // test
	gone := domain.Repo{AlertSecretHash: hashSecret("x"), ArchivedAt: &at}
	archived := NewRepoService(newHashRepos(gone))
	assert.False(t, archived.AlertSecretValid(ctx, uuid.New(), "x"))
}
