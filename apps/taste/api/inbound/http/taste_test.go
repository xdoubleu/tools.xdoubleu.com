package http_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taste "tools.xdoubleu.com/apps/taste/api"
	tastehttp "tools.xdoubleu.com/apps/taste/api/inbound/http"
	"tools.xdoubleu.com/apps/taste/api/internal/domain"
	tastedb "tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/taste/api/internal/tastetest"
	"tools.xdoubleu.com/common/api/family"
	"tools.xdoubleu.com/common/api/kit/logging"
	sharedmocks "tools.xdoubleu.com/common/api/mocks"
	"tools.xdoubleu.com/common/api/testhelper"
)

func TestTheLogAndItsStats(t *testing.T) {
	c := withPicks(t)

	log := read[tastehttp.Events](c, "/events")
	require.Len(t, log.Events, 1)
	assert.Equal(t, "Dune", log.Events[0].Title)
	assert.Equal(t, 2, log.Events[0].Signal)
	assert.True(t, tastetest.Read.Equal(*log.Events[0].At))
	assert.False(t, log.More)
	assert.Empty(t, read[tastehttp.Events](c, "/events?domain=games").Events)
	assert.Equal(t, refused, c.status(get, "/events?domain=music", nil))
	assert.Equal(t, refused, c.status(get, "/events?offset=-1", nil))

	pick := read[tastehttp.Picks](c, "/picks?domain=books").Picks[0]
	c.status(put, "/picks/"+pick.ID+"/feedback", body{"feedback": "hit"})
	stats := read[tastehttp.Stats](c, "/stats")
	assert.Equal(t, 1, stats.Domains[0].Consumed)
	assert.Equal(t, 1, stats.Domains[0].Liked)
	assert.Nil(t, stats.Domains[1].LastAt)
	assert.Equal(t, []tastehttp.Ranked{
		{Name: "sci-fi", Liked: 1, Domains: []string{"books"}},
	}, stats.TopTags)
	assert.Equal(t, "Frank Herbert", stats.TopCreators[0].Name)
	assert.Equal(t, []tastehttp.HitRate{
		{Domain: "books", Track: "more", Hits: 1, Misses: 0},
	}, stats.HitRates)
}

func TestAProfileIsWrittenOnRequest(t *testing.T) {
	c, app := newClient(t)

	before := read[tastehttp.Profile](c, "/profile")
	assert.True(t, before.Configured)
	assert.Nil(t, before.Sections)
	assert.Equal(t, early, c.status(post, "/picks/refresh", nil))

	assert.Equal(t, gone, c.status(post, "/profile/refresh", nil))
	assert.Equal(t, tooSoon, c.status(post, "/profile/refresh", nil))
	asked := read[tastehttp.Profile](c, "/profile")
	assert.True(t, asked.Pending)
	assert.NotNil(t, asked.NextRefreshAt)

	require.NoError(t, app.GenerateProfilesNow(t.Context()))
	written := read[tastehttp.Profile](c, "/profile")
	assert.Equal(t, []string{"Space opera"}, written.Sections.Know)
	assert.Equal(t, "served/model", written.Model)
	assert.NotNil(t, written.GeneratedAt)
	assert.False(t, written.Pending)

	// A new profile brings new picks, so those were asked for with it.
	assert.Equal(t, tooSoon, c.status(post, "/picks/refresh", nil))
	_, err := tastetest.DB.Exec(t.Context(), `UPDATE taste.profiles
		SET recommendations_requested_at = NULL WHERE user_id = $1`, me)
	require.NoError(t, err)
	assert.Equal(t, gone, c.status(post, "/picks/refresh", nil))
	assert.Equal(t, tooSoon, c.status(post, "/picks/refresh", nil))
}

func TestWithoutAModelNothingIsWritten(t *testing.T) {
	c := serve(t, tastetest.NewShowsApp(me, tastetest.FakeITunes{}))

	assert.False(t, read[tastehttp.Profile](c, "/profile").Configured)
	assert.False(t, read[tastehttp.Picks](c, "/picks").Configured)
	assert.Equal(t, unavailable, c.status(post, "/profile/refresh", nil))
	assert.Equal(t, unavailable, c.status(post, "/picks/refresh", nil))
}

func TestPicksCanBeJudgedAndKept(t *testing.T) {
	c := withPicks(t)

	all := read[tastehttp.Picks](c, "/picks")
	assert.Len(t, all.Picks, 2)
	assert.NotNil(t, all.GeneratedAt)
	assert.Empty(t, all.LastError)
	more := read[tastehttp.Picks](c, "/picks?track=more").Picks
	require.Len(t, more, 1)
	assert.Equal(t, "Hyperion", more[0].Title)
	assert.Equal(t, "https://src.example/hyperion", more[0].Sources[0].URL)
	assert.True(t, more[0].CanAccept)
	pick := "/picks/" + more[0].ID

	judged := want[tastehttp.Pick](
		c, ok, put, pick+"/feedback", body{"feedback": "miss"},
	)
	assert.Equal(t, "miss", judged.Feedback)
	assert.Empty(t, want[tastehttp.Pick](c, ok, del, pick+"/feedback", nil).Feedback)
	assert.Equal(t, refused, c.status(put, pick+"/feedback", body{"feedback": "seen"}))

	assert.Empty(t, read[tastehttp.Picks](c, "/picks?saved=true").Picks)
	assert.True(t, want[tastehttp.Pick](c, ok, put, pick+"/saved", nil).Saved)
	assert.Len(t, read[tastehttp.Picks](c, "/picks?saved=true").Picks, 1)
	assert.False(t, want[tastehttp.Pick](c, ok, del, pick+"/saved", nil).Saved)

	for _, id := range []string{"nope", uuid.NewString()} {
		assert.Equal(t, unknown, c.status(put, "/picks/"+id+"/saved", nil))
	}
}

func TestPicksGoToTheAppTheyAreFor(t *testing.T) {
	c := withPicks(t)
	pick := read[tastehttp.Picks](c, "/picks?domain=books").Picks[0]
	show := read[tastehttp.Picks](c, "/picks?domain=podcasts").Picks[0]
	tastetest.WantedRefs, tastetest.SeenRefs = nil, nil

	accepted := want[tastehttp.Pick](c, ok, post, "/picks/"+pick.ID+"/accept", nil)
	assert.True(t, accepted.Accepted)
	assert.Equal(t, []string{"ref-Hyperion"}, tastetest.WantedRefs)

	seen := body{"rating": 4, "unknownDate": false}
	logged := want[tastehttp.Pick](c, ok, post, "/picks/"+pick.ID+"/seen", seen)
	assert.Equal(t, domain.FeedbackSeen, logged.Feedback)
	assert.Equal(t, []string{"ref-Hyperion:4"}, tastetest.SeenRefs)

	assert.Equal(t, refused, c.status(post, "/picks/"+show.ID+"/seen", seen))
	assert.Equal(t, refused, c.status(
		post, "/picks/"+pick.ID+"/seen", body{"rating": 6, "unknownDate": false},
	))
}

func TestMailAboutNewPicks(t *testing.T) {
	c, _ := newClient(t)

	for _, enabled := range []bool{true, false} {
		assert.Equal(t, gone, c.status(put, "/picks/email", body{"enabled": enabled}))
		assert.Equal(t, enabled, read[tastehttp.Picks](c, "/picks").Email)
	}
}

func TestFavouriteShows(t *testing.T) {
	c := serve(t, tastetest.NewShowsApp(tastetest.ShowsUserID, tastetest.FakeITunes{}))
	for _, show := range read[[]tastehttp.Show](c, "/shows") {
		c.status(del, "/shows/"+show.ID, nil)
	}

	found := read[[]tastehttp.Found](c, "/search?query=history")
	require.Len(t, found, 2)
	assert.False(t, found[0].Favourite)
	assert.Equal(t, refused, c.status(get, "/search?query=h", nil))

	added := want[tastehttp.Show](c, created, post, "/shows", body{"itunesId": 1})
	assert.Equal(t, "Hardcore History", added.Title)
	assert.True(t, read[[]tastehttp.Found](c, "/search?query=history")[0].Favourite)
	assert.Equal(t, unknown, c.status(post, "/shows", body{"itunesId": 999}))

	// Nobody else sees it or can remove it.
	other := serve(
		t, tastetest.NewShowsApp(tastetest.ShowsOtherUserID, tastetest.FakeITunes{}),
	)
	assert.Empty(t, read[[]tastehttp.Show](other, "/shows"))
	assert.Equal(t, unknown, other.status(del, "/shows/"+added.ID, nil))

	assert.Len(t, read[[]tastehttp.Show](c, "/shows"), 1)
	assert.Equal(t, gone, c.status(del, "/shows/"+added.ID, nil))
	assert.Empty(t, read[[]tastehttp.Show](c, "/shows"))

	down := serve(t, tastetest.NewShowsApp(me, tastetest.DownITunes{}))
	assert.Equal(t, unavailable, down.status(get, "/search?query=history", nil))
	assert.Equal(t, unavailable, down.status(post, "/shows", body{"itunesId": 1}))
}

func TestTheBacklogOfTheVisitorAndOfTheFamily(t *testing.T) {
	c, _ := newClient(t)
	list := familyList(t)
	verdict := func(subject, id, title string) domain.BacklogVerdict {
		//nolint:exhaustruct // the rest doesn't matter here
		return domain.BacklogVerdict{
			Subject: subject, Scope: domain.ScopePersonal, Domain: "movies",
			App: "movies", ItemID: id, Title: title, Reason: "slow",
			Verdict: domain.VerdictConsiderDropping, ScoredAt: tastetest.Read,
		}
	}
	require.NoError(t, tastedb.NewBacklogVerdictsRepository(tastetest.DB).Save(
		t.Context(), []domain.BacklogVerdict{
			verdict(me, "http-1", "Mine"), verdict(list, "http-2", "Ours"),
		},
	))

	mine := read[[]tastehttp.Verdict](c, "/backlog")
	require.Len(t, mine, 1)
	assert.Equal(t, "Mine", mine[0].Title)
	ours := read[[]tastehttp.Verdict](c, "/backlog?list=family")
	require.Len(t, ours, 1)
	assert.Equal(t, "Ours", ours[0].Title)

	assert.Equal(t, unknown, c.status(put, "/backlog/movies/http-2/kept", nil))
	assert.Equal(
		t, gone, c.status(put, "/backlog/movies/http-2/kept?list=family", nil),
	)
	assert.True(t, read[[]tastehttp.Verdict](c, "/backlog?list=family")[0].Kept)
	assert.False(t, read[[]tastehttp.Verdict](c, "/backlog")[0].Kept)
}

// TestADatabaseFailureIsNotTold covers the lookup of the family and, on the
// visitor's own list, of what is stored.
func TestADatabaseFailureIsNotTold(t *testing.T) {
	down := testhelper.FailingDB{DB: nil, Fuse: &testhelper.Fuse{
		Left: 0, Err: errors.New("secret detail"), Blown: false,
	}}
	c := serve(t, taste.NewInner(
		t.Context(), sharedmocks.NewMockedAdminAuthService(me),
		logging.NewNopLogger(), tastetest.Cfg, down,
		family.NewFamilyRepository(down), tastetest.NewLLM(""), nil,
		tastetest.NoCatalogs(),
	))
	for _, request := range [][2]string{
		{get, "/stats"},
		{get, "/events"},
		{get, "/profile"},
		{get, "/picks"},
		{get, "/backlog"},
		{put, "/backlog/movies/1/kept"},
		{put, "/picks/" + uuid.NewString() + "/saved"},
	} {
		for _, list := range []string{"mine", "family"} {
			status, raw := c.send(request[0], request[1]+"?list="+list, nil)
			assert.Equal(t, http.StatusInternalServerError, status, request[1]+list)
			assert.NotContains(t, raw, "secret")
		}
	}
}
