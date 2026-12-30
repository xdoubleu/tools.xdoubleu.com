package http_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	feedshttp "tools.xdoubleu.com/apps/feeds/api/inbound/http"
	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
)

func TestStream(t *testing.T) {
	c := newClient(t)
	assert.Empty(t, read[feedshttp.Stream](c, "/stream").Items)

	feed := c.feed("Blog")
	feedstest.SeedAgedItem(t, feed, "older", 0,
		"published_at = now() - interval '3 days', "+
			"content_html = '<p>How it <b>starts</b></p>'")
	newer := feedstest.SeedAgedItem(t, feed, "newer", 0, "")

	page := read[feedshttp.Stream](c, "/stream?limit=1")
	require.Len(t, page.Items, 1)
	assert.True(t, page.More)
	assert.Equal(t, newer, page.Items[0].ID)
	assert.Equal(t, "Blog", page.Items[0].Source)
	assert.Equal(t, "New from Blog", page.Items[0].Why)

	page = read[feedshttp.Stream](c, "/stream?limit=1&offset=1")
	require.Len(t, page.Items, 1)
	assert.False(t, page.More)
	assert.Equal(t, "How it starts", page.Items[0].Summary)

	for _, query := range []string{"?limit=0", "?limit=101", "?offset=-1"} {
		assert.Equal(t, refused, c.status(get, "/stream"+query, nil), query)
	}
}

func TestItem(t *testing.T) {
	c := newClient(t)
	id := feedstest.SeedAgedItem(t, c.feed("Blog"), "post", 0,
		"content_html = '<p>Text</p>', categories = '{Go}'")
	path := "/items/" + id

	got := read[feedshttp.Article](c, path)
	assert.Equal(t, "<p>Text</p>", got.ContentHTML)
	assert.Equal(t, []string{"Go"}, got.Categories)
	assert.Equal(t, "https://example.com/post", got.Link)
	assert.Nil(t, got.ReadAt)

	assert.Equal(t, gone, c.status(post, path+"/openings", nil))
	assert.Equal(t, gone, c.status(put, path+"/bookmark", nil))
	assert.Equal(t, []string{"post"}, c.listed(""))
	assert.Equal(t, gone, c.status(del, path+"/bookmark", nil))
	assert.Empty(t, c.listed(""))

	assert.Equal(t, gone, c.status(put, path+"/read", body{"progress": 100}))
	assert.NotNil(t, read[feedshttp.Article](c, path).ReadAt)
	assert.Empty(t, c.streamed())
	assert.Equal(t, gone, c.status(del, path+"/read", nil))
	assert.Equal(t, []string{"post"}, c.streamed())
	assert.Equal(t, refused, c.status(put, path+"/read", body{"progress": 101}))

	assert.Equal(t, gone, c.status(put, path+"/dismissal", nil))
	assert.Empty(t, c.streamed())
	assert.Equal(t, gone, c.status(del, path+"/dismissal", nil))
	assert.Equal(t, []string{"post"}, c.streamed())
	assert.Equal(t, unknown, c.status(del, path+"/dismissal", nil))
}

// A link comes from another site: a browser may only get a plain web address.
func TestOnlyWebLinksArePassedOn(t *testing.T) {
	c := newClient(t)
	feed := c.feed("Blog")
	for name, link := range map[string]string{
		"script": "javascript:alert(1)", "data": "data:text/html,x",
		"mail": "mailto:a/b", "broken": "http://[", "no-host": "https:///x",
	} {
		id := feedstest.SeedAgedItem(t, feed, name, 0, "source_url = '"+link+"'")
		assert.Empty(t, read[feedshttp.Article](c, "/items/"+id).Link, link)
	}
}

func TestHiddenItemsComeBack(t *testing.T) {
	c := newClient(t)
	feed, other := c.feed("Blog"), c.feed("Other")
	expired := feedstest.SeedAgedItem(t, feed, "expired", 0, "expired_at = now()")
	feedstest.SeedAgedItem(t, other, "elsewhere", 0, "expired_at = now()")
	feedstest.SeedAgedItem(t, feed, "sponsored post", 0, "")

	rule := want[feedshttp.Rule](c, created, post, "/rules",
		body{"feed": feed, "kind": "title", "value": "Sponsored"})
	assert.Equal(t, 1, rule.Hidden)

	assert.Equal(t, []string{"expired"}, c.listed("?view=expired&feed="+feed))
	hidden := read[feedshttp.Items](c, "/items?view=filtered&limit=1")
	require.Len(t, hidden.Items, 1)
	assert.False(t, hidden.More)
	require.NotNil(t, hidden.Items[0].Rule)
	assert.Equal(t, rule.RuleMatch, *hidden.Items[0].Rule)
	assert.Equal(t, refused, c.status(get, "/items?view=all", nil))

	assert.Empty(t, c.streamed())
	for _, id := range []string{expired, hidden.Items[0].ID} {
		assert.Equal(t, gone, c.status(post, "/items/"+id+"/restore", nil))
		assert.Equal(t, conflict, c.status(post, "/items/"+id+"/restore", nil))
	}
	assert.ElementsMatch(t, []string{"expired", "sponsored post"}, c.streamed())
}

func TestSubscriptions(t *testing.T) {
	c := newClient(t)
	feed := c.feed("Blog")
	feedstest.SeedAgedItem(t, feed, "read", 0, "read_at = now()")
	feedstest.SeedAgedItem(t, feed, "unread", 0, "")
	path := "/subscriptions/" + feed

	assert.Equal(t, gone, c.status(put, path, body{"title": "Mine", "expiryDays": 3}))
	assert.Equal(t, gone, c.status(put, path, body{"title": "My blog"}))
	assert.Equal(t, refused,
		c.status(put, path, body{"title": "", "expiryDays": 3651}))
	all := read[[]feedshttp.Subscription](c, "/subscriptions")
	require.Len(t, all, 1)
	assert.Equal(t, "My blog", all[0].Title)
	assert.Equal(t, 3, all[0].ExpiryDays)
	assert.Equal(t, "rss", all[0].Kind)

	stats := read[[]feedshttp.Stats](c, "/stats")
	require.Len(t, stats, 1)
	assert.Equal(t, 2, stats[0].Items)
	assert.InDelta(t, 0.5, stats[0].ReadRate, 0.001)

	refresh := func(done func() bool) {
		assert.Equal(t, accepted, c.status(post, path+"/refresh", nil))
		require.Eventually(t, done, 5*time.Second, 20*time.Millisecond)
	}
	failed := func() bool {
		return read[[]feedshttp.Subscription](c, "/subscriptions")[0].LastError != ""
	}
	delete(feedstest.MockWebFetch.Responses, all[0].URL)
	refresh(failed)
	feedstest.MockWebFetch.SetBody(all[0].URL, "application/rss+xml", []byte(
		feedstest.RssXML("Blog", feedstest.RssItem{
			Title: "New", Link: "https://example.com/new", GUID: "new",
			Content: feedstest.ItemContent,
		})))
	refresh(func() bool { return !failed() })
	assert.ElementsMatch(t, []string{"New", "unread"}, c.streamed())

	assert.Equal(t, gone, c.status(del, path, nil))
	assert.Empty(t, read[[]feedshttp.Subscription](c, "/subscriptions"))
}

func TestSubscribe(t *testing.T) {
	c := newClient(t)
	subscribe := func(in body) int { return c.status(post, "/subscriptions", in) }

	letter := want[feedshttp.NewSubscription](c, created, post, "/subscriptions",
		body{"kind": "email", "title": "Weekly"})
	assert.Equal(t, "email", letter.Kind)
	assert.True(t, strings.HasSuffix(letter.Address, "@mail.example.com"))
	assert.Empty(t, letter.URL)
	assert.Equal(t, accepted,
		c.status(post, "/subscriptions/"+letter.ID+"/refresh", nil))

	site := feedstest.UniqueBlogBase() + "/blog"
	feedstest.MockWebFetch.SetHTML(site, `<html><head><title>A site</title></head>
		<body><a href="/blog/a-first-post">A first post about something</a>
		<a href="/blog/a-second-post">A second post about something</a></body></html>`)
	assert.Equal(t, "site", want[feedshttp.NewSubscription](
		c, created, post, "/subscriptions", body{"kind": "site", "url": site}).Kind)
	assert.Equal(t, conflict, subscribe(body{"kind": "site", "url": site}))

	for _, in := range []body{
		{"kind": "rss", "url": "file:///etc/passwd"},
		{"kind": "rss", "url": "https://example.com/none"},
		{"kind": "rss"},
		{"kind": "site", "url": "https://example.com/none"},
		{"kind": "email", "url": "https://example.com/feed"},
		{"kind": "podcast"},
	} {
		assert.Equal(t, refused, subscribe(in), in)
	}

	noMail := feedstest.App.Config
	noMail.EmailInboundDomain = ""
	assert.Equal(t, unavailable, as(t,
		sharedmocks.NewMockedAuthService(feedstest.UserID), noMail,
	).status(post, "/subscriptions", body{"kind": "email"}))
}

func TestRules(t *testing.T) {
	c := newClient(t)
	everywhere := body{"kind": "category", "value": "Ads"}
	rule := want[feedshttp.Rule](c, created, post, "/rules", everywhere)
	assert.Empty(t, rule.Feed)
	assert.Equal(t, conflict, c.status(post, "/rules", everywhere))
	assert.Equal(t, refused, c.status(post, "/rules",
		body{"kind": "title", "value": " "}))
	assert.Equal(t, refused, c.status(post, "/rules",
		body{"kind": "link", "value": "x"}))
	assert.Equal(t, unknown, c.status(post, "/rules",
		body{"kind": "title", "value": "x", "feed": "none"}))

	assert.Len(t, read[[]feedshttp.Rule](c, "/rules"), 1)
	assert.Equal(t, gone, c.status(del, "/rules/"+rule.ID, nil))
	assert.Equal(t, unknown, c.status(del, "/rules/"+rule.ID, nil))
	assert.Empty(t, read[[]feedshttp.Rule](c, "/rules"))
}

func TestSuggestions(t *testing.T) {
	c := newClient(t)
	named, nameless := c.feed("Blog"), c.feed("")
	for _, feed := range []string{named, nameless} {
		for range 10 {
			feedstest.DismissItemInDB(t, feedstest.SeedAgedItem(
				t, feed, "ad", 0, "categories = '{Ads}'"))
		}
	}

	rules := read[[]feedshttp.SuggestedRule](c, "/suggestions/rules")
	require.Len(t, rules, 2)
	for _, rule := range rules {
		assert.Equal(t, "Ads", rule.Category)
		assert.Equal(t, 10, rule.Items)
		assert.Equal(t, rule.Feed == named, rule.Name == "Blog")
		assert.NotEmpty(t, rule.Name)
	}
	assert.Equal(t, gone,
		c.status(del, "/suggestions/rules?category=ads&feed="+named, nil))
	assert.Equal(t, refused,
		c.status(del, "/suggestions/rules?category=&feed="+named, nil))
	assert.Len(t, read[[]feedshttp.SuggestedRule](c, "/suggestions/rules"), 1)

	drops := read[[]feedshttp.SuggestedDrop](c, "/suggestions/drops")
	require.Len(t, drops, 2)
	assert.Equal(t, "dismissed", drops[0].Reason)
	assert.Equal(t, 10, drops[0].Dismissed)
	assert.Equal(t, gone, c.status(del, "/suggestions/drops/"+named, nil))
	assert.Len(t, read[[]feedshttp.SuggestedDrop](c, "/suggestions/drops"), 1)
}

func TestSettings(t *testing.T) {
	c := newClient(t)
	for _, daily := range []bool{true, false} {
		for _, problem := range []bool{true, false} {
			assert.Equal(t, gone, c.status(put, "/settings",
				body{"dailyEmail": daily, "problemEmail": problem}))
			got := read[feedshttp.Settings](c, "/settings")
			assert.Equal(t, daily, got.DailyEmail)
			assert.Equal(t, problem, got.ProblemEmail)
		}
	}
}

func TestOnlyAnAdminSeesEveryonesFailingFeeds(t *testing.T) {
	c := newClient(t)
	feed := c.feed("Broken")
	_, err := feedstest.DB.Exec(t.Context(), `UPDATE feeds.feeds
		SET last_error = 'down', consecutive_failures = 4 WHERE id = $1`, feed)
	require.NoError(t, err)

	assert.Equal(t, forbidden, c.status(get, "/unhealthy", nil))
	admin := as(t,
		sharedmocks.NewMockedAdminAuthService(uuid.NewString()), feedstest.App.Config)
	failing := read[[]feedshttp.UnhealthyFeed](admin, "/unhealthy")
	require.Len(t, failing, 1)
	assert.Equal(t, "down", failing[0].LastError)
	assert.Equal(t, 4, failing[0].Failures)
}

func TestNobodyReachesTheFeedsOfAnother(t *testing.T) {
	c := newClient(t)
	feed := c.feed("Private")
	item := feedstest.SeedAgedItem(t, feed, "post", 0, "bookmarked = true")
	feedstest.DismissItemInDB(t, item)
	hidden := feedstest.SeedAgedItem(t, feed, "hidden", 0, "expired_at = now()")
	rule := want[feedshttp.Rule](c, created, post, "/rules",
		body{"kind": "title", "value": "x"}).ID

	other := stranger(t)
	for _, path := range []string{
		"/subscriptions", "/stats", "/rules", "/suggestions/rules", "/suggestions/drops",
	} {
		assert.Empty(t, read[[]any](other, path), path)
	}
	assert.Empty(t, other.streamed())
	for _, query := range []string{"", "?view=expired", "?view=expired&feed=" + feed} {
		assert.Empty(t, other.listed(query), query)
	}
	for _, at := range []struct {
		method, path string
		in           any
	}{
		{get, "/items/" + item, nil},
		{post, "/items/" + item + "/openings", nil},
		{put, "/items/" + item + "/read", body{}},
		{del, "/items/" + item + "/read", nil},
		{put, "/items/" + item + "/bookmark", nil},
		{del, "/items/" + item + "/bookmark", nil},
		{put, "/items/" + item + "/dismissal", nil},
		{del, "/items/" + item + "/dismissal", nil},
		{post, "/items/" + hidden + "/restore", nil},
		{put, "/subscriptions/" + feed, body{"title": "Taken"}},
		{del, "/subscriptions/" + feed, nil},
		{post, "/subscriptions/" + feed + "/refresh", nil},
		{post, "/rules", body{"kind": "title", "value": "x", "feed": feed}},
		{del, "/rules/" + rule, nil},
		{del, "/suggestions/rules?category=x&feed=" + feed, nil},
		{del, "/suggestions/drops/" + feed, nil},
	} {
		assert.Equal(t, unknown, other.status(at.method, at.path, at.in),
			at.method+" "+at.path)
	}
	assert.Len(t, read[[]feedshttp.Subscription](c, "/subscriptions"), 1)
}
