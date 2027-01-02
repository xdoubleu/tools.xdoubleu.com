package taste_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	tastehttp "tools.xdoubleu.com/apps/taste/api/inbound/http"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/consumption"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
)

// profileApp is the app with an OpenRouter key and llm, as authService's
// user, over the book source; the user's profile row is cleared first.
func profileApp(
	t *testing.T,
	authService auth.Service,
	llm *tastetest.FakeLLM,
) (*taste.Taste, apiClient) {
	t.Helper()
	_, err := tastetest.DB.Exec(context.Background(),
		"DELETE FROM taste.profiles WHERE user_id = $1", tastetest.UserID)
	require.NoError(t, err)

	cfg := tastetest.Cfg
	cfg.OpenRouterAPIKey = "test-key"
	a := taste.NewInner(
		context.Background(),
		authService,
		logging.NewNopLogger(),
		cfg,
		tastetest.DB,
		tastetest.Family,
		llm,
		nil,
		tastetest.NoCatalogs(),
		tastetest.UserSource{
			Name:   "books",
			Events: []consumption.Event{tastetest.Book},
			Err:    nil,
		},
	)
	return a, serveApp(t, a)
}

func getProfile(t *testing.T, c apiClient) tastehttp.Profile {
	t.Helper()
	return readAPI[tastehttp.Profile](c, "/profile")
}

func refreshProfile(c apiClient) int {
	c.t.Helper()
	return c.status(http.MethodPost, "/profile/refresh", nil)
}

func TestProfile_NotConfigured(t *testing.T) {
	c := newTestClient(t)
	p := getProfile(t, c)
	assert.False(t, p.Configured)
	assert.Nil(t, p.Sections)
	assert.Equal(t, http.StatusServiceUnavailable, refreshProfile(c))
}

func TestProfile_RefreshGeneratesAndRateLimits(t *testing.T) {
	llm := tastetest.NewLLM(tastetest.ProfileJSON)
	a, c := profileApp(t, sharedmocks.NewMockedAdminAuthService(tastetest.UserID), llm)

	p := getProfile(t, c)
	assert.True(t, p.Configured)
	assert.Nil(t, p.Sections)
	assert.False(t, p.Pending)
	assert.Nil(t, p.NextRefreshAt)

	assert.Equal(t, http.StatusNoContent, refreshProfile(c))
	assert.Equal(t, http.StatusTooManyRequests, refreshProfile(c))
	p = getProfile(t, c)
	assert.True(t, p.Pending)
	require.NotNil(t, p.NextRefreshAt)
	assert.WithinDuration(t, time.Now().Add(6*time.Hour), *p.NextRefreshAt, time.Minute)

	require.NoError(t, a.GenerateProfilesNow(context.Background()))
	p = getProfile(t, c)
	assert.False(t, p.Pending)
	assert.Empty(t, p.LastError)
	assert.Equal(t, "served/model", p.Model)
	require.NotNil(t, p.Sections)
	assert.Equal(t, "You love big ideas in science fiction.", p.Sections.Summary)
	assert.Equal(t, []string{"Space opera"}, p.Sections.Know)
	assert.Len(t, p.Sections.Like, 6, "capped at six bullets")
	assert.Empty(t, p.Sections.Drifting)
	assert.Equal(t, []string{"Short survival games"}, p.Sections.Bounce)
	require.NotNil(t, p.GeneratedAt)
	assert.WithinDuration(t, time.Now(), *p.GeneratedAt, time.Minute)

	require.Equal(t, 1, llm.ProfileCalls())
	req := llm.Requests[0]
	assert.Equal(t, tastetest.Cfg.TasteGeneratorModel, req.Model)
	assert.Equal(t, "taste_profile", req.SchemaName)
	assert.Nil(t, req.WebSearch)
	require.Len(t, req.Messages, 2)
	assert.Contains(t, req.Messages[1].Content, "Dune — Frank Herbert [sci-fi]")

	// Fresh, so the next run leaves it alone.
	require.NoError(t, a.GenerateProfilesNow(context.Background()))
	assert.Equal(t, 1, llm.ProfileCalls())
}

func TestProfile_FailureKeepsLastProfile(t *testing.T) {
	llm := tastetest.NewLLM(tastetest.ProfileJSON)
	a, c := profileApp(t, sharedmocks.NewMockedAdminAuthService(tastetest.UserID), llm)
	require.NoError(t, a.GenerateProfilesNow(context.Background()))

	_, err := tastetest.DB.Exec(context.Background(), `
		UPDATE taste.profiles SET pending = true, requested_at = NULL
		WHERE user_id = $1`, tastetest.UserID)
	require.NoError(t, err)
	llm.Err = errors.New("openrouter: status 402: credit limit for key sk-123")
	require.ErrorContains(t, a.GenerateProfilesNow(context.Background()), "status 402")

	p := getProfile(t, c)
	assert.Equal(t, "The model service failed.", p.LastError, "details stay in logs")
	assert.False(t, p.Pending)
	require.NotNil(t, p.Sections, "the previous profile stays")

	// Failed attempts count too, so it isn't retried hourly.
	require.NoError(t, a.GenerateProfilesNow(context.Background()))
	assert.Equal(t, 2, llm.ProfileCalls())
}

func TestProfile_InvalidAnswers(t *testing.T) {
	for _, content := range []string{`not json`, `{"summary": "  "}`} {
		llm := tastetest.NewLLM(content)
		a, c := profileApp(
			t,
			sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
			llm,
		)
		require.Error(t, a.GenerateProfilesNow(context.Background()))
		p := getProfile(t, c)
		assert.Equal(t, "The model's answer couldn't be read.", p.LastError)
		assert.Nil(t, p.Sections)
	}
}

func TestProfile_SourceFailureIsNoted(t *testing.T) {
	_, err := tastetest.DB.Exec(context.Background(),
		"DELETE FROM taste.profiles WHERE user_id = $1", tastetest.UserID)
	require.NoError(t, err)
	cfg := tastetest.Cfg
	cfg.OpenRouterAPIKey = "test-key"
	llm := tastetest.NewLLM(tastetest.ProfileJSON)
	a := taste.NewInner(
		context.Background(),
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		logging.NewNopLogger(),
		cfg,
		tastetest.DB,
		tastetest.Family,
		llm,
		nil,
		tastetest.NoCatalogs(),
		tastetest.UserSource{Name: "books", Events: nil, Err: errors.New("db down")},
	)
	require.ErrorContains(t, a.GenerateProfilesNow(context.Background()), "db down")
	assert.Zero(t, llm.ProfileCalls())
	var lastError string
	require.NoError(t, tastetest.DB.QueryRow(context.Background(),
		"SELECT last_error FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&lastError))
	assert.Equal(t, "Your history couldn't be read.", lastError)
}

func TestProfile_RefreshDuringGenerationStaysPending(t *testing.T) {
	llm := tastetest.NewLLM(tastetest.ProfileJSON)
	a, c := profileApp(t, sharedmocks.NewMockedAdminAuthService(tastetest.UserID), llm)
	llm.During = func() { assert.Equal(t, http.StatusNoContent, refreshProfile(c)) }

	require.NoError(t, a.GenerateProfilesNow(context.Background()))
	p := getProfile(t, c)
	require.NotNil(t, p.Sections)
	assert.True(t, p.Pending, "the mid-run request still gets its own run")
}

func TestProfile_NothingConsumedClearsTheProfile(t *testing.T) {
	llm := tastetest.NewLLM(tastetest.ProfileJSON)
	withBook, _ := profileApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		llm,
	)
	require.NoError(t, withBook.GenerateProfilesNow(context.Background()))
	_, err := tastetest.DB.Exec(context.Background(),
		"UPDATE taste.profiles SET pending = true WHERE user_id = $1", tastetest.UserID)
	require.NoError(t, err)

	cfg := tastetest.Cfg
	cfg.OpenRouterAPIKey = "test-key"
	empty := taste.NewInner(
		context.Background(),
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		logging.NewNopLogger(),
		cfg,
		tastetest.DB,
		tastetest.Family,
		llm,
		nil,
		tastetest.NoCatalogs(),
	)
	require.NoError(t, empty.GenerateProfilesNow(context.Background()))
	assert.Equal(t, 1, llm.ProfileCalls(), "no completion for an empty log")

	c := serveApp(t, empty)
	p := getProfile(t, c)
	assert.Nil(t, p.Sections, "no profile outlives the data it came from")
	assert.Nil(t, p.GeneratedAt)
	assert.Empty(t, p.Model)
	assert.False(t, p.Pending)
	assert.Equal(t, "There's nothing in your history to write a profile from yet.",
		p.LastError)
}

func TestProfile_JobSkipsUsersWithoutTasteAccess(t *testing.T) {
	llm := tastetest.NewLLM(tastetest.ProfileJSON)
	noApps := sharedmocks.NewMockedAuthServiceWithApps(tastetest.UserID)
	a, _ := profileApp(t, noApps, llm)
	require.NoError(t, a.GenerateProfilesNow(context.Background()))
	assert.Zero(t, llm.ProfileCalls())
}

func TestProfile_JobIdleWithoutKey(t *testing.T) {
	llm := tastetest.NewLLM(tastetest.ProfileJSON)
	a := taste.NewInner(
		context.Background(),
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		logging.NewNopLogger(),
		tastetest.Cfg,
		tastetest.DB,
		tastetest.Family,
		llm,
		nil,
		tastetest.NoCatalogs(),
	)
	require.NoError(t, a.GenerateProfilesNow(context.Background()))
	assert.Zero(t, llm.ProfileCalls())
}
