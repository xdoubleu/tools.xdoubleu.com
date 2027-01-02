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
	"tools.xdoubleu.com/common/api/consumption"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/kit/openrouter"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/notifications"
	"tools.xdoubleu.com/common/api/testhelper"
)

func listRecs(
	t *testing.T,
	c apiClient,
	domain, track string,
) tastehttp.Picks {
	t.Helper()
	path := "/picks"
	switch {
	case domain != "" && track != "":
		path = "/picks?domain=" + domain + "&track=" + track
	case domain != "":
		path = "/picks?domain=" + domain
	case track != "":
		path = "/picks?track=" + track
	}
	return readAPI[tastehttp.Picks](c, path)
}

func savedTitles(t *testing.T, c apiClient) []string {
	t.Helper()
	resp := readAPI[tastehttp.Picks](c, "/picks?saved=true")
	var out []string
	for _, r := range resp.Picks {
		out = append(out, r.Title)
	}
	return out
}

func TestRecommendations(t *testing.T) {
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)

	before := listRecs(t, c, "", "")
	assert.Empty(t, before.Picks)
	assert.Nil(t, before.GeneratedAt)

	require.NoError(t, a.GenerateProfilesNow(context.Background()))

	all := listRecs(t, c, "", "")
	require.Len(t, all.Picks, 2)
	assert.Empty(t, all.LastError)
	require.NotNil(t, all.GeneratedAt)
	assert.WithinDuration(t, time.Now(), *all.GeneratedAt, time.Minute)

	r := all.Picks[0]
	assert.NotEmpty(t, r.ID)
	assert.Equal(t, "books", r.Domain)
	assert.Equal(t, "more", r.Track)
	assert.Equal(t, "Hyperion", r.Title)
	assert.Equal(t, "Dan Simmons", r.Creator)
	assert.Equal(t, 1989, r.Year)
	assert.Equal(t, "https://cat.example/Hyperion", r.URL)
	assert.Equal(t, "https://img.example/Hyperion", r.ImageURL)
	assert.Equal(t, "Like Dune.", r.Why)
	assert.Equal(t, 88, r.Score)
	require.Len(t, r.Sources, 1)
	assert.Equal(t, "https://src.example/hyperion", r.Sources[0].URL)
	assert.Equal(t, "Hyperion, reviewed", r.Sources[0].Title)

	podcasts := listRecs(t, c, "podcasts", "broaden")
	require.Len(t, podcasts.Picks, 1)
	assert.Equal(t, "Radiolab", podcasts.Picks[0].Title)
	assert.Empty(t, listRecs(t, c, "podcasts", "more").Picks)
}

func TestRecommendations_HiddenWithoutAppAccess(t *testing.T) {
	onlyTaste := sharedmocks.NewMockedAuthServiceWithApps(tastetest.UserID, "taste")
	_, c := recsClient(t, onlyTaste, nil)
	id := insertPick(t, "Hidden")
	assert.Empty(t, listRecs(t, c, "", "").Picks)

	ctx := context.Background()
	assert.Equal(
		t, http.StatusNotFound,
		c.status(http.MethodPut, "/picks/"+id+"/saved", nil),
	)

	_, err := tastetest.DB.Exec(ctx,
		"UPDATE taste.recommendations SET feedback = 'hit' WHERE id = $1", id)
	require.NoError(t, err)
	stats := readAPI[tastehttp.Stats](c, "/stats")
	assert.Empty(t, stats.HitRates, "books hit rates need books access")
}

// insertPick stores a books pick as the latest run and returns its id.
func insertPick(t *testing.T, title string) string {
	t.Helper()
	ctx := context.Background()
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	_, err := tastetest.DB.Exec(ctx, `
		INSERT INTO taste.profiles (user_id, recommended_at) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET recommended_at = $2`, tastetest.UserID, at)
	require.NoError(t, err)
	var id string
	require.NoError(t, tastetest.DB.QueryRow(ctx, `
		INSERT INTO taste.recommendations
		    (user_id, domain, track, title, score, generated_at)
		VALUES ($1, 'books', 'more', $2, 50, $3) RETURNING id`, tastetest.UserID, title, at,
	).Scan(&id))
	return id
}

func TestRecommendations_FeedbackSaveAccept(t *testing.T) {
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	ctx := context.Background()
	require.NoError(t, a.GenerateProfilesNow(ctx))
	first := listRecs(t, c, "", "").Picks
	require.Len(t, first, 2)
	hyperion, radiolab := first[0], first[1]
	assert.Empty(t, hyperion.Feedback)
	assert.True(t, hyperion.CanAccept, "a book with a ref")
	assert.False(t, radiolab.CanAccept, "podcasts have no backlog")

	fb := wantAPI[tastehttp.Pick](
		c, http.StatusOK, http.MethodPut, "/picks/"+hyperion.ID+"/feedback",
		body{"feedback": "hit"},
	)
	assert.Equal(t, "hit", fb.Feedback)
	saved := wantAPI[tastehttp.Pick](
		c, http.StatusOK, http.MethodPut, "/picks/"+hyperion.ID+"/saved", nil,
	)
	assert.True(t, saved.Saved)
	assert.Equal(t, []string{"Hyperion"}, savedTitles(t, c))

	stats := readAPI[tastehttp.Stats](c, "/stats")
	require.Len(t, stats.HitRates, 1)
	assert.Equal(t, "books", stats.HitRates[0].Domain)
	assert.Equal(t, "more", stats.HitRates[0].Track)
	assert.Equal(t, 1, stats.HitRates[0].Hits)
	assert.Zero(t, stats.HitRates[0].Misses)

	// The next run drops Hyperion as a candidate, keeps the touched pick and
	// replaces the untouched Radiolab.
	_, err := tastetest.DB.Exec(ctx,
		"UPDATE taste.profiles SET pending = true WHERE user_id = $1", tastetest.UserID)
	require.NoError(t, err)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	second := listRecs(t, c, "", "").Picks
	require.Len(t, second, 1)
	assert.Equal(t, "Radiolab", second[0].Title)
	assert.NotEqual(t, radiolab.ID, second[0].ID)
	assert.Equal(t, []string{"Hyperion"}, savedTitles(t, c))

	tastetest.WantedRefs = nil
	acc := wantAPI[tastehttp.Pick](
		c, http.StatusOK, http.MethodPost, "/picks/"+hyperion.ID+"/accept", nil,
	)
	assert.True(t, acc.Accepted)
	assert.Equal(t, []string{"ref-Hyperion"}, tastetest.WantedRefs)

	acc = wantAPI[tastehttp.Pick](
		c, http.StatusOK, http.MethodPost, "/picks/"+second[0].ID+"/accept", nil,
	)
	assert.True(t, acc.Saved, "no podcasts backlog: saved")
	assert.False(t, acc.Accepted)
	assert.Equal(t, []string{"Hyperion", "Radiolab"}, savedTitles(t, c))
}

func TestRecommendations_MarkSeen(t *testing.T) {
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	ctx := context.Background()
	require.NoError(t, a.GenerateProfilesNow(ctx))
	first := listRecs(t, c, "", "").Picks
	require.Len(t, first, 2)
	hyperion, radiolab := first[0], first[1]
	assert.True(t, hyperion.CanMarkSeen)
	assert.False(t, radiolab.CanMarkSeen)

	assert.Equal(
		t, http.StatusUnprocessableEntity,
		c.status(http.MethodPost, "/picks/"+radiolab.ID+"/seen",
			body{"rating": 0, "unknownDate": false}),
	)
	assert.Equal(
		t, http.StatusUnprocessableEntity,
		c.status(http.MethodPost, "/picks/"+hyperion.ID+"/seen",
			body{"rating": 6, "unknownDate": false}),
	)

	tastetest.SeenRefs = nil
	res := wantAPI[tastehttp.Pick](
		c, http.StatusOK, http.MethodPost, "/picks/"+hyperion.ID+"/seen",
		body{"rating": 4, "unknownDate": false},
	)
	assert.Equal(t, "seen", res.Feedback)
	assert.Equal(t, []string{"ref-Hyperion:4"}, tastetest.SeenRefs)

	open := listRecs(t, c, "", "").Picks
	require.Len(t, open, 1)
	assert.Equal(t, "Radiolab", open[0].Title)
}

func TestRecommendations_MutationErrors(t *testing.T) {
	_, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	id := insertPick(t, "Known")

	assert.Equal(
		t, http.StatusUnprocessableEntity,
		c.status(http.MethodPut, "/picks/"+id+"/feedback", body{"feedback": "meh"}),
	)
	assert.Equal(
		t, http.StatusNotFound,
		c.status(http.MethodPut, "/picks/nope/saved", nil),
	)
	assert.Equal(
		t, http.StatusNotFound,
		c.status(http.MethodPost,
			"/picks/00000000-0000-0000-0000-000000000000/accept", nil),
	)

	cleared := wantAPI[tastehttp.Pick](
		c, http.StatusOK, http.MethodDelete, "/picks/"+id+"/feedback", nil,
	)
	assert.Empty(t, cleared.Feedback)
}

func TestRecommendations_InvalidArguments(t *testing.T) {
	c := newTestClient(t)
	for _, path := range []string{
		"/picks?domain=music",
		"/picks?track=sideways",
	} {
		assert.Equal(t, http.StatusUnprocessableEntity, c.status(http.MethodGet, path, nil))
	}
}

func TestGetStats_HitRateReadFails(t *testing.T) {
	pool := testhelper.ConnectTestDB(tastetest.Cfg.DBDsn)
	a := taste.NewInner(
		context.Background(),
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		logging.NewNopLogger(),
		tastetest.Cfg,
		pool,
		tastetest.Family,
		tastetest.PickLLM{},
		nil,
		tastetest.PickCatalogs(),
		tastetest.UserSource{
			Name:   "books",
			Events: []consumption.Event{tastetest.Book},
			Err:    nil,
		},
	)
	c := serveApp(t, a)
	pool.Close()

	_, raw := c.send(http.MethodGet, "/stats", nil)
	assert.NotEmpty(t, raw)
	assert.Equal(t, http.StatusInternalServerError,
		c.status(http.MethodGet, "/stats", nil))
}

// recordingMail records the emails the app queues.
type recordingMail struct {
	to, subject, body []string
}

func (m *recordingMail) EnqueueTo(
	to, subject, body string, onResult notifications.OnResult,
) {
	m.to = append(m.to, to)
	m.subject = append(m.subject, subject)
	m.body = append(m.body, body)
	if onResult != nil {
		_ = onResult(context.Background(), nil)
	}
}

func TestRecommendations_EmailsNewPicks(t *testing.T) {
	mail := &recordingMail{to: nil, subject: nil, body: nil}
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		mail,
	)
	assert.True(t, listRecs(t, c, "", "").Email, "on until turned off")

	require.NoError(t, a.GenerateProfilesNow(context.Background()))

	require.Len(t, mail.to, 1)
	assert.NotEmpty(t, mail.to[0])
	assert.Equal(t, "2 new recommendations for you", mail.subject[0])
	assert.Contains(t, mail.body[0], "- Hyperion (books): Like Dune.\n")
	assert.Contains(t, mail.body[0], "- Radiolab (podcasts): Big ideas, by ear.\n")
}

func TestRecommendations_NoEmailWhenTurnedOff(t *testing.T) {
	mail := &recordingMail{to: nil, subject: nil, body: nil}
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		mail,
	)
	ctx := context.Background()

	assert.Equal(
		t, http.StatusNoContent,
		c.status(http.MethodPut, "/picks/email", body{"enabled": false}),
	)
	assert.False(t, listRecs(t, c, "", "").Email)

	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Empty(t, mail.to, "opted out")
	assert.Len(t, listRecs(t, c, "", "").Picks, 2, "picks are still written")

	assert.Equal(
		t, http.StatusNoContent,
		c.status(http.MethodPut, "/picks/email", body{"enabled": true}),
	)
	assert.True(t, listRecs(t, c, "", "").Email)
}

func TestRecommendations_RetriedWhenPicksNeverFinished(t *testing.T) {
	ctx := context.Background()
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	require.Len(t, listRecs(t, c, "", "").Picks, 2)
	var generated time.Time
	require.NoError(t, tastetest.DB.QueryRow(ctx,
		"SELECT generated_at FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&generated))

	// A restart killed the picks step after the profile was saved.
	lose := func(attempted string) {
		_, err := tastetest.DB.Exec(ctx, `
			DELETE FROM taste.recommendations WHERE user_id = $1`, tastetest.UserID)
		require.NoError(t, err)
		_, err = tastetest.DB.Exec(ctx, `
			UPDATE taste.profiles
			SET recommended_at = NULL, recommendations_attempted_at = `+attempted+`
			WHERE user_id = $1`, tastetest.UserID)
		require.NoError(t, err)
	}
	lose("NULL")
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Len(t, listRecs(t, c, "", "").Picks, 2, "picks are retried")
	var after time.Time
	require.NoError(t, tastetest.DB.QueryRow(ctx,
		"SELECT generated_at FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&after))
	assert.True(t, generated.Equal(after), "from the stored profile")

	lose("generated_at + interval '1 second'")
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Empty(
		t,
		listRecs(t, c, "", "").Picks,
		"backs off after an attempt",
	)

	lose("generated_at - interval '1 second'")
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Len(t, listRecs(t, c, "", "").Picks, 2,
		"an attempt from before the profile doesn't count")

	lose("now() - interval '7 hours'")
	_, err := tastetest.DB.Exec(ctx, `
		UPDATE taste.profiles SET generated_at = now() - interval '8 hours'
		WHERE user_id = $1`, tastetest.UserID)
	require.NoError(t, err)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Len(t, listRecs(t, c, "", "").Picks, 2, "retried once it is over")
}

func refreshPicks(c apiClient) int {
	c.t.Helper()
	return c.status(http.MethodPost, "/picks/refresh", nil)
}

func TestRecommendations_RefreshOnTheirOwn(t *testing.T) {
	ctx := context.Background()
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	assert.Equal(t, http.StatusConflict, refreshPicks(c))

	require.NoError(t, a.GenerateProfilesNow(ctx))
	first := listRecs(t, c, "", "")
	assert.False(t, first.Pending)
	assert.Nil(t, first.NextRefreshAt)
	var profileAt time.Time
	require.NoError(t, tastetest.DB.QueryRow(ctx,
		"SELECT generated_at FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&profileAt))

	assert.Equal(t, http.StatusNoContent, refreshPicks(c))
	assert.Equal(t, http.StatusTooManyRequests, refreshPicks(c))
	resp := listRecs(t, c, "", "")
	assert.True(t, resp.Pending)
	require.NotNil(t, resp.NextRefreshAt)
	assert.WithinDuration(t, time.Now().Add(6*time.Hour), *resp.NextRefreshAt, time.Minute)
	assert.Nil(t, getProfile(t, c).NextRefreshAt, "the profile has its own cooldown")

	require.NoError(t, a.GenerateProfilesNow(ctx))
	resp = listRecs(t, c, "", "")
	assert.False(t, resp.Pending)
	assert.Len(t, resp.Picks, 2)
	assert.NotEqual(t, first.Picks[0].ID, resp.Picks[0].ID, "new picks")
	var after time.Time
	require.NoError(t, tastetest.DB.QueryRow(ctx,
		"SELECT generated_at FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&after))
	assert.True(t, profileAt.Equal(after), "the profile is kept")
}

func TestRecommendations_ProfileRefreshQueuesPicks(t *testing.T) {
	ctx := context.Background()
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	require.NoError(t, a.GenerateProfilesNow(ctx))

	assert.Equal(t, http.StatusNoContent, refreshProfile(c))
	resp := listRecs(t, c, "", "")
	assert.True(t, resp.Pending, "pending until the picks are written too")
	assert.NotNil(t, resp.NextRefreshAt)
	assert.Equal(t, http.StatusTooManyRequests, refreshPicks(c))

	// A restart killed the run after the profile was saved.
	_, err := tastetest.DB.Exec(ctx, `
		UPDATE taste.profiles SET pending = false, generated_at = now()
		WHERE user_id = $1`, tastetest.UserID)
	require.NoError(t, err)
	assert.True(t, listRecs(t, c, "", "").Pending)

	require.NoError(t, a.GenerateProfilesNow(ctx))
	resp = listRecs(t, c, "", "")
	assert.False(t, resp.Pending)
	assert.Len(t, resp.Picks, 2)
}

func TestRecommendations_RefreshNotConfigured(t *testing.T) {
	assert.Equal(t, http.StatusServiceUnavailable, refreshPicks(newTestClient(t)))
}

func TestRecommendations_RequestPendingUntilAttempted(t *testing.T) {
	ctx := context.Background()
	a, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	require.NoError(t, a.GenerateProfilesNow(ctx))

	// Asked for after the latest attempt started, e.g. while it ran.
	_, err := tastetest.DB.Exec(ctx, `
		UPDATE taste.profiles
		SET recommendations_attempted_at = now() - interval '1 hour',
		    recommendations_requested_at = now() - interval '30 minutes'
		WHERE user_id = $1`, tastetest.UserID)
	require.NoError(t, err)
	assert.True(t, listRecs(t, c, "", "").Pending)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.False(t, listRecs(t, c, "", "").Pending)
}

// failingPicksLLM writes profiles but fails every pick proposal, counting them.
type failingPicksLLM struct {
	tastetest.PickLLM

	proposals int
}

func (f *failingPicksLLM) Complete(
	ctx context.Context, req openrouter.Request,
) (*openrouter.Response, error) {
	if req.SchemaName == "taste_candidates" {
		f.proposals++
		return nil, errors.New("openrouter down")
	}
	return f.PickLLM.Complete(ctx, req)
}

func TestRecommendations_FailedPicksBackOff(t *testing.T) {
	ctx := context.Background()
	_, c := recsClient(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		nil,
	)
	llm := &failingPicksLLM{PickLLM: tastetest.PickLLM{}, proposals: 0}
	cfg := tastetest.Cfg
	cfg.OpenRouterAPIKey = "test-key"
	a := taste.NewInner(
		context.Background(),
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		logging.NewNopLogger(),
		cfg,
		tastetest.DB,
		tastetest.Family,
		llm,
		nil,
		tastetest.PickCatalogs(),
		tastetest.UserSource{
			Name:   "books",
			Events: []consumption.Event{tastetest.Book},
			Err:    nil,
		},
	)

	require.ErrorContains(t, a.GenerateProfilesNow(ctx), "openrouter down")
	resp := listRecs(t, c, "", "")
	assert.Equal(t, "The model service failed.", resp.LastError)
	assert.Equal(t, 1, llm.proposals)

	// The profile is fresh and the attempt recent: nothing runs.
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Equal(t, 1, llm.proposals, "no retry within the back-off")

	_, err := tastetest.DB.Exec(ctx, `
		UPDATE taste.profiles
		SET recommendations_attempted_at = now() - interval '7 hours'
		WHERE user_id = $1`, tastetest.UserID)
	require.NoError(t, err)
	require.ErrorContains(t, a.GenerateProfilesNow(ctx), "openrouter down")
	assert.Equal(t, 2, llm.proposals, "retried once it is over")
}
