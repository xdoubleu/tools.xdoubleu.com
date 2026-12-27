package taste_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	tastev1 "tools.xdoubleu.com/gen/taste/v1"
	"tools.xdoubleu.com/gen/taste/v1/tastev1connect"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/kit/api/openrouter"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/notifications"
	"tools.xdoubleu.com/platform/api/testhelper"
)

func listRecs(
	t *testing.T,
	c tastev1connect.TasteServiceClient,
	domain, track string,
) *tastev1.ListRecommendationsResponse {
	t.Helper()
	resp, err := c.ListRecommendations(
		context.Background(),
		&tastev1.ListRecommendationsRequest{
			Domain:    domain,
			Track:     track,
			SavedOnly: false,
		},
	)
	require.NoError(t, err)
	return resp
}

func savedTitles(t *testing.T, c tastev1connect.TasteServiceClient) []string {
	t.Helper()
	resp, err := c.ListRecommendations(
		context.Background(),
		&tastev1.ListRecommendationsRequest{Domain: "", Track: "", SavedOnly: true},
	)
	require.NoError(t, err)
	var out []string
	for _, r := range resp.Recommendations {
		out = append(out, r.Title)
	}
	return out
}

func TestRecommendations(t *testing.T) {
	a, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
	)

	before := listRecs(t, c, "", "")
	assert.Empty(t, before.Recommendations)
	assert.Empty(t, before.GeneratedAt)

	require.NoError(t, a.GenerateProfilesNow(context.Background()))

	all := listRecs(t, c, "", "")
	require.Len(t, all.Recommendations, 2)
	assert.Empty(t, all.LastError)
	at, err := time.Parse(time.RFC3339, all.GeneratedAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), at, time.Minute)

	r := all.Recommendations[0]
	assert.NotEmpty(t, r.Id)
	assert.Equal(t, "books", r.Domain)
	assert.Equal(t, "more", r.Track)
	assert.Equal(t, "Hyperion", r.Title)
	assert.Equal(t, "Dan Simmons", r.Creator)
	assert.Equal(t, int32(1989), r.Year)
	assert.Equal(t, "https://cat.example/Hyperion", r.Url)
	assert.Equal(t, "https://img.example/Hyperion", r.ImageUrl)
	assert.Equal(t, "Like Dune.", r.Why)
	assert.Equal(t, int32(88), r.Score)
	require.Len(t, r.Sources, 1)
	assert.Equal(t, "https://src.example/hyperion", r.Sources[0].Url)
	assert.Equal(t, "Hyperion, reviewed", r.Sources[0].Title)

	podcasts := listRecs(t, c, "podcasts", "broaden")
	require.Len(t, podcasts.Recommendations, 1)
	assert.Equal(t, "Radiolab", podcasts.Recommendations[0].Title)
	assert.Empty(t, listRecs(t, c, "podcasts", "more").Recommendations)
}

func TestRecommendations_HiddenWithoutAppAccess(t *testing.T) {
	// The mocked non-admin user may open neither books nor podcasts.
	_, c := tastetest.RecsApp(t, sharedmocks.NewMockedAuthService(tastetest.UserID))
	id := insertPick(t, "Hidden")
	assert.Empty(t, listRecs(t, c, "", "").Recommendations)

	ctx := context.Background()
	_, err := c.SetSaved(ctx, &tastev1.SetSavedRequest{Id: id, Saved: true})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	_, err = tastetest.DB.Exec(ctx,
		"UPDATE taste.recommendations SET feedback = 'hit' WHERE id = $1", id)
	require.NoError(t, err)
	stats, err := c.GetStats(ctx, &tastev1.GetStatsRequest{})
	require.NoError(t, err)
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
	a, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
	)
	ctx := context.Background()
	require.NoError(t, a.GenerateProfilesNow(ctx))
	first := listRecs(t, c, "", "").Recommendations
	require.Len(t, first, 2)
	hyperion, radiolab := first[0], first[1]
	assert.Empty(t, hyperion.Feedback)
	assert.True(t, hyperion.CanAccept, "a book with a ref")
	assert.False(t, radiolab.CanAccept, "podcasts have no backlog")

	fb, err := c.SetFeedback(
		ctx,
		&tastev1.SetFeedbackRequest{Id: hyperion.Id, Feedback: "hit"},
	)
	require.NoError(t, err)
	assert.Equal(t, "hit", fb.Recommendation.Feedback)
	saved, err := c.SetSaved(
		ctx,
		&tastev1.SetSavedRequest{Id: hyperion.Id, Saved: true},
	)
	require.NoError(t, err)
	assert.True(t, saved.Recommendation.Saved)
	assert.Equal(t, []string{"Hyperion"}, savedTitles(t, c))

	stats, err := c.GetStats(ctx, &tastev1.GetStatsRequest{})
	require.NoError(t, err)
	require.Len(t, stats.HitRates, 1)
	assert.Equal(t, "books", stats.HitRates[0].Domain)
	assert.Equal(t, "more", stats.HitRates[0].Track)
	assert.Equal(t, int32(1), stats.HitRates[0].Hits)
	assert.Zero(t, stats.HitRates[0].Misses)

	// The next run drops Hyperion as a candidate, keeps the touched pick and
	// replaces the untouched Radiolab.
	_, err = tastetest.DB.Exec(ctx,
		"UPDATE taste.profiles SET pending = true WHERE user_id = $1", tastetest.UserID)
	require.NoError(t, err)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	second := listRecs(t, c, "", "").Recommendations
	require.Len(t, second, 1)
	assert.Equal(t, "Radiolab", second[0].Title)
	assert.NotEqual(t, radiolab.Id, second[0].Id)
	assert.Equal(t, []string{"Hyperion"}, savedTitles(t, c))

	tastetest.WantedRefs = nil
	acc, err := c.AcceptRecommendation(
		ctx,
		&tastev1.AcceptRecommendationRequest{Id: hyperion.Id},
	)
	require.NoError(t, err)
	assert.True(t, acc.Recommendation.Accepted)
	assert.Equal(t, []string{"ref-Hyperion"}, tastetest.WantedRefs)

	acc, err = c.AcceptRecommendation(
		ctx,
		&tastev1.AcceptRecommendationRequest{Id: second[0].Id},
	)
	require.NoError(t, err)
	assert.True(t, acc.Recommendation.Saved, "no podcasts backlog: saved")
	assert.False(t, acc.Recommendation.Accepted)
	assert.Equal(t, []string{"Hyperion", "Radiolab"}, savedTitles(t, c))
}

func TestRecommendations_MarkSeen(t *testing.T) {
	a, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
	)
	ctx := context.Background()
	require.NoError(t, a.GenerateProfilesNow(ctx))
	first := listRecs(t, c, "", "").Recommendations
	require.Len(t, first, 2)
	hyperion, radiolab := first[0], first[1]
	assert.True(t, hyperion.CanMarkSeen)
	assert.False(t, radiolab.CanMarkSeen)

	_, err := c.MarkRecommendationSeen(
		ctx, &tastev1.MarkRecommendationSeenRequest{Id: radiolab.Id},
	)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	_, err = c.MarkRecommendationSeen(
		ctx, &tastev1.MarkRecommendationSeenRequest{Id: hyperion.Id, Rating: 6},
	)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	tastetest.SeenRefs = nil
	res, err := c.MarkRecommendationSeen(
		ctx, &tastev1.MarkRecommendationSeenRequest{Id: hyperion.Id, Rating: 4},
	)
	require.NoError(t, err)
	assert.Equal(t, "seen", res.Recommendation.Feedback)
	assert.Equal(t, []string{"ref-Hyperion:4"}, tastetest.SeenRefs)

	open := listRecs(t, c, "", "").Recommendations
	require.Len(t, open, 1)
	assert.Equal(t, "Radiolab", open[0].Title)
}

func TestRecommendations_MutationErrors(t *testing.T) {
	_, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
	)
	ctx := context.Background()
	id := insertPick(t, "Known")

	_, err := c.SetFeedback(ctx, &tastev1.SetFeedbackRequest{Id: id, Feedback: "meh"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	_, err = c.SetSaved(ctx, &tastev1.SetSavedRequest{Id: "nope", Saved: true})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	_, err = c.AcceptRecommendation(
		ctx,
		&tastev1.AcceptRecommendationRequest{
			Id: "00000000-0000-0000-0000-000000000000",
		},
	)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	cleared, err := c.SetFeedback(
		ctx,
		&tastev1.SetFeedbackRequest{Id: id, Feedback: ""},
	)
	require.NoError(t, err)
	assert.Empty(t, cleared.Recommendation.Feedback)
}

func TestRecommendations_InvalidArguments(t *testing.T) {
	c := tastetest.NewClient(t)
	for _, req := range []*tastev1.ListRecommendationsRequest{
		{Domain: "music", Track: ""},
		{Domain: "", Track: "sideways"},
	} {
		_, err := c.ListRecommendations(context.Background(), req)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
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
	ts := httptest.NewServer(gatetest.BuildMux(a))
	t.Cleanup(ts.Close)
	c := tastev1connect.NewTasteServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
	pool.Close()

	_, err := c.GetStats(context.Background(),
		&tastev1.GetStatsRequest{})
	assert.Error(t, err)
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
	a, c := tastetest.RecsAppMail(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		mail,
	)
	assert.True(t, listRecs(t, c, "", "").EmailNewPicks, "on until turned off")

	require.NoError(t, a.GenerateProfilesNow(context.Background()))

	require.Len(t, mail.to, 1)
	assert.NotEmpty(t, mail.to[0])
	assert.Equal(t, "2 new recommendations for you", mail.subject[0])
	assert.Contains(t, mail.body[0], "- Hyperion (books): Like Dune.\n")
	assert.Contains(t, mail.body[0], "- Radiolab (podcasts): Big ideas, by ear.\n")
}

func TestRecommendations_NoEmailWhenTurnedOff(t *testing.T) {
	mail := &recordingMail{to: nil, subject: nil, body: nil}
	a, c := tastetest.RecsAppMail(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
		mail,
	)
	ctx := context.Background()

	_, err := c.SetEmailNewPicks(ctx, &tastev1.SetEmailNewPicksRequest{Enabled: false})
	require.NoError(t, err)
	assert.False(t, listRecs(t, c, "", "").EmailNewPicks)

	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Empty(t, mail.to, "opted out")
	assert.Len(t, listRecs(t, c, "", "").Recommendations, 2, "picks are still written")

	_, err = c.SetEmailNewPicks(ctx, &tastev1.SetEmailNewPicksRequest{Enabled: true})
	require.NoError(t, err)
	assert.True(t, listRecs(t, c, "", "").EmailNewPicks)
}

func TestRecommendations_RetriedWhenPicksNeverFinished(t *testing.T) {
	ctx := context.Background()
	a, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
	)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	require.Len(t, listRecs(t, c, "", "").Recommendations, 2)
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
	assert.Len(t, listRecs(t, c, "", "").Recommendations, 2, "picks are retried")
	var after time.Time
	require.NoError(t, tastetest.DB.QueryRow(ctx,
		"SELECT generated_at FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&after))
	assert.True(t, generated.Equal(after), "from the stored profile")

	lose("generated_at + interval '1 second'")
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Empty(
		t,
		listRecs(t, c, "", "").Recommendations,
		"backs off after an attempt",
	)

	lose("generated_at - interval '1 second'")
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Len(t, listRecs(t, c, "", "").Recommendations, 2,
		"an attempt from before the profile doesn't count")

	lose("now() - interval '7 hours'")
	_, err := tastetest.DB.Exec(ctx, `
		UPDATE taste.profiles SET generated_at = now() - interval '8 hours'
		WHERE user_id = $1`, tastetest.UserID)
	require.NoError(t, err)
	require.NoError(t, a.GenerateProfilesNow(ctx))
	assert.Len(t, listRecs(t, c, "", "").Recommendations, 2, "retried once it is over")
}

func refreshPicks(c tastev1connect.TasteServiceClient) error {
	_, err := c.RefreshRecommendations(context.Background(),
		&tastev1.RefreshRecommendationsRequest{Shared: false})
	return err
}

func TestRecommendations_RefreshOnTheirOwn(t *testing.T) {
	ctx := context.Background()
	a, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
	)
	err := refreshPicks(c)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.ErrorContains(t, err, "no profile")

	require.NoError(t, a.GenerateProfilesNow(ctx))
	first := listRecs(t, c, "", "")
	assert.False(t, first.Pending)
	assert.Empty(t, first.NextRefreshAt)
	var profileAt time.Time
	require.NoError(t, tastetest.DB.QueryRow(ctx,
		"SELECT generated_at FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&profileAt))

	require.NoError(t, refreshPicks(c))
	err = refreshPicks(c)
	assert.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(err))
	assert.ErrorContains(t, err, "refreshed in the last 6h0m0s")
	resp := listRecs(t, c, "", "")
	assert.True(t, resp.Pending)
	next, err := time.Parse(time.RFC3339, resp.NextRefreshAt)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(6*time.Hour), next, time.Minute)
	assert.Empty(t, getProfile(t, c).NextRefreshAt, "the profile has its own cooldown")

	require.NoError(t, a.GenerateProfilesNow(ctx))
	resp = listRecs(t, c, "", "")
	assert.False(t, resp.Pending)
	assert.Len(t, resp.Recommendations, 2)
	assert.NotEqual(t, first.Recommendations[0].Id, resp.Recommendations[0].Id,
		"new picks")
	var after time.Time
	require.NoError(t, tastetest.DB.QueryRow(ctx,
		"SELECT generated_at FROM taste.profiles WHERE user_id = $1", tastetest.UserID,
	).Scan(&after))
	assert.True(t, profileAt.Equal(after), "the profile is kept")
}

func TestRecommendations_ProfileRefreshQueuesPicks(t *testing.T) {
	ctx := context.Background()
	a, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
	)
	require.NoError(t, a.GenerateProfilesNow(ctx))

	require.NoError(t, tastetest.Refresh(c))
	resp := listRecs(t, c, "", "")
	assert.True(t, resp.Pending, "pending until the picks are written too")
	assert.NotEmpty(t, resp.NextRefreshAt)
	assert.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(refreshPicks(c)))

	// A restart killed the run after the profile was saved.
	_, err := tastetest.DB.Exec(ctx, `
		UPDATE taste.profiles SET pending = false, generated_at = now()
		WHERE user_id = $1`, tastetest.UserID)
	require.NoError(t, err)
	assert.True(t, listRecs(t, c, "", "").Pending)

	require.NoError(t, a.GenerateProfilesNow(ctx))
	resp = listRecs(t, c, "", "")
	assert.False(t, resp.Pending)
	assert.Len(t, resp.Recommendations, 2)
}

func TestRecommendations_RefreshNotConfigured(t *testing.T) {
	err := refreshPicks(tastetest.NewClient(t))
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}

func TestRecommendations_RequestPendingUntilAttempted(t *testing.T) {
	ctx := context.Background()
	a, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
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
	_, c := tastetest.RecsApp(
		t,
		sharedmocks.NewMockedAdminAuthService(tastetest.UserID),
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
