package rpc_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
)

func TestRefreshFeed_Scrape_CategoryRule_FiltersWithoutFetchingContent(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog"
	oldURL := base + "/posts/older-announcement-with-long-title"
	newURL := base + "/posts/newer-announcement-with-long-title"
	cardHTML := func(u, title, cat string) string {
		return `<li><article><h2><a href="` + u + `">` + title + `</a></h2>` +
			`<div fs-list-field="category">` + cat + `</div></article></li>`
	}
	feedstest.MockWebFetch.SetHTML(indexURL, `<!DOCTYPE html><html><body><ul>`+
		cardHTML(oldURL, "Older announcement with long title", "Product announcements")+
		`</ul></body></html>`)
	feedstest.MockWebFetch.SetHTML(oldURL, feedstest.ArticlePageHTML("Older"))
	feedstest.MockWebFetch.SetHTML(newURL, feedstest.ArticlePageHTML("Newer"))

	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url: indexURL, Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedID := created.Feed.Id
	waitForItemCount(t, client, feedID, 1)

	rule := createRule(t, client, feedID,
		feedsv1.FilterRuleKind_FILTER_RULE_KIND_CATEGORY, "Product announcements")
	assert.Equal(t, int32(1), rule.FilteredCount)
	assert.Empty(t, inboxBySourceURL(t, client, feedID))

	feedstest.MockWebFetch.SetHTML(indexURL, `<!DOCTYPE html><html><body><ul>`+
		cardHTML(newURL, "Newer announcement with long title", "Product Announcements")+
		cardHTML(oldURL, "Older announcement with long title", "Product announcements")+
		`</ul></body></html>`)
	refreshed, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: feedID},
	)
	require.NoError(t, err)

	assert.Equal(t, int32(0), refreshed.Ingested)
	assert.Zero(t, countFetches(newURL), "a filtered link must not be fetched")
	assert.Equal(
		t,
		2,
		feedstest.CountSeenRows(t, feedID),
		"the filtered link is stored as seen",
	)
	assert.Empty(t, inboxBySourceURL(t, client, feedID))
	assert.Equal(t, int32(2), listedRule(t, client, rule.Id).FilteredCount)
}

func TestRefreshFeed_RSS_CategoryRule_KeepsOnlyEmbeddedContent(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	first := base + "/first"
	feedID := createRuleFeed(t, client, feedURL,
		ruleRSSItem{"First", first, []string{"Keep"}, feedstest.ItemContent},
	)
	rule := createRule(t, client, feedID,
		feedsv1.FilterRuleKind_FILTER_RULE_KIND_CATEGORY, "Skip")

	linked, embedded := base+"/linked", base+"/embedded"
	feedstest.MockWebFetch.SetHTML(linked, feedstest.ArticlePageHTML("Linked"))
	feedstest.MockWebFetch.SetBody(feedURL, "application/rss+xml", []byte(ruleRSSXML(
		ruleRSSItem{"Linked", linked, []string{"skip"}, ""},
		ruleRSSItem{"Embedded", embedded, []string{"Skip"}, feedstest.ItemContent},
		ruleRSSItem{"First", first, []string{"Keep"}, feedstest.ItemContent},
	)))
	refreshed, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: feedID},
	)
	require.NoError(t, err)

	assert.Equal(t, int32(0), refreshed.Ingested)
	assert.Zero(t, countFetches(linked), "a filtered link must not be fetched")
	assert.Equal(t, int32(2), listedRule(t, client, rule.Id).FilteredCount)
	assert.Equal(t, map[string]string{linked: "", embedded: feedstest.ItemContent},
		storedContent(t, feedID, linked, embedded))
}

// storedContent maps each source URL to its stored body; filtered items
// have no RPC yet.
func storedContent(t *testing.T, feedID string, urls ...string) map[string]string {
	t.Helper()
	rows, err := feedstest.DB.Query(context.Background(), `
		SELECT source_url, content_html FROM feeds.items
		WHERE feed_id = $1 AND source_url = ANY($2) AND filtered_at IS NOT NULL
	`, feedID, urls)
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var u, body string
		require.NoError(t, rows.Scan(&u, &body))
		out[u] = body
	}
	require.NoError(t, rows.Err())
	return out
}

func TestCreateFilterRule_GlobalTitle_FiltersEveryFeedIncludingEmail(t *testing.T) {
	mux := feedstest.GetRoutes()
	emailFeedID, token, client := feedstest.CreateEmailFeedFor(t, mux)
	stub := feedstest.NewResendReceivingStub(t)
	stub.HTML = "<p>Sponsored newsletter body</p>"
	marker := "promo-" + uuid.NewString()

	baseA, baseB := feedstest.UniqueBlogBase(), feedstest.UniqueBlogBase()
	feedA := createRuleFeed(
		t,
		client,
		baseA+"/feed.xml",
		ruleRSSItem{
			"Big " + marker + " sale",
			baseA + "/sale",
			nil,
			feedstest.ItemContent,
		},
		ruleRSSItem{"Regular post", baseA + "/regular", nil, feedstest.ItemContent},
	)
	feedB := createRuleFeed(
		t,
		client,
		baseB+"/feed.xml",
		ruleRSSItem{
			"Another " + marker,
			baseB + "/another",
			nil,
			feedstest.ItemContent,
		},
	)

	rule := createRule(t, client, "",
		feedsv1.FilterRuleKind_FILTER_RULE_KIND_TITLE, marker)
	assert.Empty(t, rule.FeedId)
	assert.Equal(t, int32(2), rule.FilteredCount)
	assert.Equal(
		t,
		[]string{baseA + "/regular"},
		keys(inboxBySourceURL(t, client, feedA)),
	)
	assert.Empty(t, inboxBySourceURL(t, client, feedB))

	body := feedstest.InboundPayload(
		token+"@mail.example.com",
		"This week: "+marker,
		"email-rule",
	)
	headers := feedstest.SignEmailWebhookBody(
		t,
		feedstest.EmailWebhookSecret(),
		"msg-rule",
		body,
	)
	feedstest.PostWebhook(mux, body, headers)

	sourceURL := "mailto:" + emailFeedID + "/" + feedstest.MessageIDFor("email-rule")
	assert.Nil(t, feedstest.ItemBySourceURL(t, client, sourceURL))
	assert.Equal(t, map[string]string{sourceURL: stub.HTML},
		storedContent(t, emailFeedID, sourceURL), "email body is kept")
	assert.Equal(t, int32(3), listedRule(t, client, rule.Id).FilteredCount)
}

func keys(m map[string]*feedsv1.Item) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
