package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	feedsv1 "tools.xdoubleu.com/gen/feeds/v1"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
	"tools.xdoubleu.com/internal/kit/pagination"
	"tools.xdoubleu.com/internal/kit/webfetch"
)

// waitForFeedPollHealth waits until feedID's etag is stored. The import writes
// items before the fetch result, so waitForFeedImport alone is too early for
// poll-health assertions.
func waitForFeedPollHealth(
	t *testing.T,
	client feedsv1connect.FeedServiceClient,
	feedID string,
) *feedsv1.Feed {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var etag *string
		require.NoError(t, feedstest.DB.QueryRow(
			context.Background(),
			"SELECT etag FROM feeds.feeds WHERE id = $1", feedID,
		).Scan(&etag))
		if etag != nil && *etag != "" {
			resp, err := client.ListFeeds(
				context.Background(), &feedsv1.ListFeedsRequest{},
			)
			require.NoError(t, err)
			return findFeed(resp.Feeds, feedID)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("feed %s never recorded its initial fetch result", feedID)
	return nil
}

func TestListFeeds_Empty(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	resp, err := client.ListFeeds(
		context.Background(), &feedsv1.ListFeedsRequest{},
	)
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestCreateFeed_RSS_Success(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"My Blog",
			feedstest.RssItem{
				Title:   "Post One",
				Link:    base + "/one",
				GUID:    "guid-1",
				Content: feedstest.ItemContent,
			},
		)),
	)

	client := feedstest.NewFeedsClient(t)
	resp, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Feed.Id)
	assert.Equal(t, "My Blog", resp.Feed.Title)
	assert.Equal(t, "rss", resp.Feed.SourceType)

	feedstest.WaitForFeedImport(t, client, resp.Feed.Id)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	found := false
	for _, item := range items.Items {
		if item.SourceUrl == base+"/one" {
			found = true
			assert.Equal(t, "Post One", item.Title)
			// The list carries only the flag; the body comes from GetFeedItem.
			assert.True(t, item.HasContent)
			assert.Empty(t, item.ContentHtml)
			assert.Contains(
				t,
				feedstest.FetchItemContent(t, client, item.Id),
				"Lorem ipsum",
			)
		}
	}
	assert.True(t, found, "imported item should be listed")
}

func TestCreateFeed_InvalidURL(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: "not a url"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestCreateFeed_NotAFeed(t *testing.T) {
	url := feedstest.UniqueBlogBase() + "/not-a-feed"
	feedstest.MockWebFetch.SetBody(url, "text/html", []byte("<html>not xml</html>"))

	client := feedstest.NewFeedsClient(t)
	_, err := client.CreateFeed(
		context.Background(), &feedsv1.CreateFeedRequest{Url: url},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestCreateFeed_FetchesLinkedPageWhenNoEmbeddedContent(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed-linked.xml"
	itemURL := base + "/linked-post"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Linked Blog", feedstest.RssItem{
				Title:   "Linked Post",
				Link:    itemURL,
				GUID:    "lp1",
				Content: "",
			},
		)),
	)
	feedstest.MockWebFetch.SetHTML(
		itemURL,
		feedstest.ArticlePageHTML("Linked Post Body"),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	var found *feedsv1.Item
	for _, item := range items.Items {
		if item.SourceUrl == itemURL {
			found = item
		}
	}
	require.NotNil(t, found)
	assert.True(t, found.HasContent)
	assert.Contains(t, feedstest.FetchItemContent(t, client, found.Id), "Lorem ipsum")
}

func TestCreateFeed_CapsItemsPerPoll(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed-cap.xml"

	items := make([]feedstest.RssItem, 0, 25)
	for i := 0; i < 25; i++ {
		id := uuid.NewString()
		items = append(
			items,
			feedstest.RssItem{
				Title:   "Post " + id,
				Link:    base + "/" + id,
				GUID:    id,
				Content: feedstest.ItemContent,
			},
		)
	}
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML("Cap Blog", items...)),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)

	// Capped guids are still marked seen, so wait for all 25 rows.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) &&
		feedstest.CountSeenRows(t, created.Feed.Id) < len(items) {
		time.Sleep(20 * time.Millisecond)
	}
	require.Equal(
		t, len(items), feedstest.CountSeenRows(t, created.Feed.Id),
		"every guid should be marked seen",
	)

	resp, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	withContent := 0
	for _, item := range resp.Items {
		if item.FeedId != created.Feed.Id {
			continue
		}
		withContent++
	}
	assert.Equal(
		t,
		20,
		withContent,
		"only the per-poll cap's worth should be listed",
	)
}

// blogIndexHTML builds an index page with one post-like link.
func blogIndexHTML(postURL, postTitle string) string {
	return `<!DOCTYPE html><html><head><title>Scraped Blog</title></head><body>` +
		`<nav><a href="/">Home</a></nav>` +
		`<article><a href="` + postURL + `">` + postTitle + `</a></article>` +
		`</body></html>`
}

func TestCreateFeed_Scrape_Success(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog"
	postURL := base + "/posts/announcing-something-new"
	feedstest.MockWebFetch.SetHTML(
		indexURL, blogIndexHTML(postURL, "Announcing something brand new today"),
	)
	feedstest.MockWebFetch.SetHTML(
		postURL,
		feedstest.ArticlePageHTML("Announcing Something New"),
	)

	client := feedstest.NewFeedsClient(t)
	resp, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Feed.Id)
	assert.Equal(t, "Scraped Blog", resp.Feed.Title)
	assert.Equal(t, "scrape", resp.Feed.SourceType)

	feedstest.WaitForFeedImport(t, client, resp.Feed.Id)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	found := false
	for _, item := range items.Items {
		if item.SourceUrl == postURL {
			found = true
			assert.True(t, item.HasContent)
			assert.Contains(
				t,
				feedstest.FetchItemContent(t, client, item.Id),
				"Lorem ipsum",
			)
		}
	}
	assert.True(t, found, "discovered post should be imported")
}

func TestCreateFeed_Scrape_NoPostsFound(t *testing.T) {
	indexURL := feedstest.UniqueBlogBase() + "/blog"
	feedstest.MockWebFetch.SetHTML(
		indexURL, `<html><body><a href="/about">About</a></body></html>`,
	)

	client := feedstest.NewFeedsClient(t)
	_, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestCreateFeed_Scrape_InvalidURL(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  "not a url",
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestCreateFeed_Scrape_IndexFetchFails(t *testing.T) {
	// Never registered, so the initial fetch 404s.
	indexURL := feedstest.UniqueBlogBase() + "/blog-never-registered"

	client := feedstest.NewFeedsClient(t)
	_, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestCreateFeed_Scrape_Duplicate(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-dup"
	postURL := base + "/posts/dup-post-with-a-long-title"
	feedstest.MockWebFetch.SetHTML(
		indexURL,
		blogIndexHTML(postURL, "Dup post with a long title"),
	)
	feedstest.MockWebFetch.SetHTML(postURL, feedstest.ArticlePageHTML("Dup Post"))

	client := feedstest.NewFeedsClient(t)
	_, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)

	_, err = client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeAlreadyExists, connect.CodeOf(err))
}

func TestCreateFeed_Scrape_ContentFetchFails(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-unreachable"
	postURL := base + "/posts/unreachable-post-with-a-long-title"
	feedstest.MockWebFetch.SetHTML(
		indexURL, blogIndexHTML(postURL, "Unreachable post with a long title"),
	)
	// postURL is never registered, so the item is dropped and marked seen.

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && feedstest.CountSeenRows(t, created.Feed.Id) < 1 {
		time.Sleep(20 * time.Millisecond)
	}
	require.Equal(
		t, 1, feedstest.CountSeenRows(t, created.Feed.Id),
		"failed link should still be marked seen",
	)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	for _, item := range items.Items {
		assert.NotEqual(
			t, created.Feed.Id, item.FeedId,
			"error/skip dedup marker should not be user-visible",
		)
	}
}

func TestRefreshFeed_Scrape_NotModified(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-nm"
	postURL := base + "/posts/nm-post-with-a-long-title"
	feedstest.MockWebFetch.SetHTML(
		indexURL,
		blogIndexHTML(postURL, "NM post with a long title"),
	)
	feedstest.MockWebFetch.SetHTML(postURL, feedstest.ArticlePageHTML("NM Post"))

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	feedstest.MockWebFetch.SetNotModified(indexURL)
	refreshed, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(0), refreshed.Ingested)
}

func TestRefreshFeed_Scrape_DiscoverFails(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-goes-empty"
	postURL := base + "/posts/seed-post-that-will-vanish"
	feedstest.MockWebFetch.SetHTML(
		indexURL,
		blogIndexHTML(postURL, "Seed post that will vanish"),
	)
	feedstest.MockWebFetch.SetHTML(postURL, feedstest.ArticlePageHTML("Seed Post"))

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	// With no post-like links left, RefreshFeed must surface the error.
	feedstest.MockWebFetch.SetHTML(
		indexURL, `<html><body><a href="/about">About</a></body></html>`,
	)
	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

// blogIndexHTMLTwoLinks builds an index page with two post-like links.
func blogIndexHTMLTwoLinks(url1, title1, url2, title2 string) string {
	return `<!DOCTYPE html><html><head><title>Two Post Blog</title></head><body>` +
		`<article><a href="` + url1 + `">` + title1 + `</a></article>` +
		`<article><a href="` + url2 + `">` + title2 + `</a></article>` +
		`</body></html>`
}

func TestCreateFeed_Scrape_DedupesByCanonicalURL(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-utm"
	postURL := base + "/posts/tracked-post-with-a-long-title"
	// Two hrefs differing only in utm_ params must be ingested once.
	feedstest.MockWebFetch.SetHTML(indexURL, blogIndexHTMLTwoLinks(
		postURL+"?utm_source=twitter", "Tracked post with a long title (twitter)",
		postURL+"?utm_source=newsletter", "Tracked post with a long title (newsletter)",
	))
	feedstest.MockWebFetch.SetHTML(postURL, feedstest.ArticlePageHTML("Tracked Post"))

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)
	// Give the import time to wrongly ingest the duplicate, if it would.
	time.Sleep(50 * time.Millisecond)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	count := 0
	for _, item := range items.Items {
		if item.FeedId == created.Feed.Id {
			count++
		}
	}
	assert.Equal(t, 1, count, "the two utm-tagged hrefs should dedupe to one item")
}

func TestScrape_DedupesSameTitleUnderDifferentURLs(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-title-dup"
	const title = "One post republished under two paths"
	blogURL := base + "/blog/one-post"
	resURL := base + "/resources/articles/one-post"
	feedstest.MockWebFetch.SetHTML(blogURL, feedstest.ArticlePageHTML("One Post"))
	feedstest.MockWebFetch.SetHTML(resURL, feedstest.ArticlePageHTML("One Post"))
	feedstest.MockWebFetch.SetHTML(indexURL, blogIndexHTMLTwoLinks(
		blogURL, title, resURL, title,
	))

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	countItems := func() int {
		items, listErr := client.ListFeedItems(
			context.Background(),
			&feedsv1.ListFeedItemsRequest{},
		)
		require.NoError(t, listErr)
		n := 0
		for _, item := range items.Items {
			if item.FeedId == created.Feed.Id {
				n++
			}
		}
		return n
	}
	assert.Equal(t, 1, countItems(), "same title in one batch dedupes")

	// A later poll that only exposes the other URL must not re-add the post.
	otherURL := base + "/archive/one-post"
	feedstest.MockWebFetch.SetHTML(otherURL, feedstest.ArticlePageHTML("One Post"))
	feedstest.MockWebFetch.SetHTML(indexURL, blogIndexHTMLTwoLinks(
		blogURL, title, otherURL, "  "+strings.ToUpper(title)+" ",
	))
	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, 1, countItems(), "known title under a new URL is skipped")
}

func TestCreateFeed_Scrape_CapsItemsPerPoll(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-cap"

	html := `<!DOCTYPE html><html><head><title>Cap Blog</title></head><body>`
	postURLs := make([]string, 0, 25)
	for i := 0; i < 25; i++ {
		id := uuid.NewString()
		postURL := base + "/posts/" + id
		postURLs = append(postURLs, postURL)
		html += `<article><a href="` + postURL + `">Cap post number with a long title ` +
			id + `</a></article>`
		feedstest.MockWebFetch.SetHTML(
			postURL,
			feedstest.ArticlePageHTML("Cap Post "+id),
		)
	}
	html += `</body></html>`
	feedstest.MockWebFetch.SetHTML(indexURL, html)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)

	// The import ingests maxItemsPerPoll and leaves the overflow unseen.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) &&
		feedstest.CountSeenRows(t, created.Feed.Id) < 20 {
		time.Sleep(20 * time.Millisecond)
	}
	require.Equal(t, 20, feedstest.CountSeenRows(t, created.Feed.Id),
		"the per-poll cap's worth should be seen; overflow stays pending")

	resp, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	withContent := 0
	for _, item := range resp.Items {
		if item.FeedId != created.Feed.Id {
			continue
		}
		withContent++
	}
	assert.Equal(
		t,
		20,
		withContent,
		"only the per-poll cap's worth should be listed",
	)

	// The next poll backfills the leftover five.
	require.NoError(t, feedstest.App.RunPollNow(context.Background()))
	require.Eventually(t, func() bool {
		return feedstest.CountSeenRows(t, created.Feed.Id) == len(postURLs)
	}, 5*time.Second, 20*time.Millisecond,
		"the next poll must pick up the pending overflow — never mark it seen")

	resp, err = client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	withContent = 0
	for _, item := range resp.Items {
		if item.FeedId != created.Feed.Id {
			continue
		}
		withContent++
	}
	assert.Equal(t, len(postURLs), withContent,
		"the second poll must backfill what the first poll's cap deferred")
}

func TestCreateFeed_Scrape_TitleUsesAnchorText(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-no-title"
	postURL := base + "/posts/untitled-post-with-a-long-title"
	feedstest.MockWebFetch.SetHTML(
		indexURL, blogIndexHTML(postURL, "Untitled post with a long anchor title"),
	)
	// The page has no <title>/<h1>, proving the anchor text wins over the
	// URL fallback.
	feedstest.MockWebFetch.SetHTML(postURL, `<!DOCTYPE html><html><body><article><p>`+
		`Lorem ipsum dolor sit amet, consectetur adipiscing elit. Sed do `+
		`eiusmod tempor incididunt ut labore et dolore magna aliqua. Ut `+
		`enim ad minim veniam, quis nostrud exercitation ullamco laboris `+
		`nisi ut aliquip ex ea commodo consequat.</p></article></body></html>`)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	var found *feedsv1.Item
	for _, item := range items.Items {
		if item.SourceUrl == postURL {
			found = item
		}
	}
	require.NotNil(t, found)
	assert.Equal(t, "Untitled post with a long anchor title", found.Title)
}

func TestRefreshFeed_Scrape_NewPost_Ingests(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	indexURL := base + "/blog-refresh"
	seedURL := base + "/posts/seed-post-with-a-long-title"
	feedstest.MockWebFetch.SetHTML(
		indexURL,
		blogIndexHTML(seedURL, "Seed post with a long title"),
	)
	feedstest.MockWebFetch.SetHTML(seedURL, feedstest.ArticlePageHTML("Seed Post"))

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Url:  indexURL,
			Kind: feedsv1.FeedKind_FEED_KIND_SCRAPE,
		},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	newURL := base + "/posts/new-post-with-a-long-title-too"
	feedstest.MockWebFetch.SetHTML(
		indexURL, blogIndexHTML(newURL, "New post with a long title too"),
	)
	feedstest.MockWebFetch.SetHTML(newURL, feedstest.ArticlePageHTML("New Post"))

	refreshed, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(1), refreshed.Ingested)
}

func TestRefreshFeed_InvalidID(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: "not-a-uuid"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestRefreshFeed_UnknownFeed_NotFound(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: uuid.NewString()},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestRefreshFeed_NotModified_IngestsNothing(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed-nm.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"NM Blog",
			feedstest.RssItem{
				Title:   "Post",
				Link:    base + "/nm1",
				GUID:    "nm1",
				Content: feedstest.ItemContent,
			},
		)),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)

	feedstest.MockWebFetch.SetNotModified(feedURL)
	refreshed, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(0), refreshed.Ingested)
}

func TestRefreshFeed_NewPost_Ingests(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed-refresh.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Refresh Blog",
			feedstest.RssItem{
				Title:   "Seed",
				Link:    base + "/seed",
				GUID:    "seed",
				Content: feedstest.ItemContent,
			},
		)),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Refresh Blog",
			feedstest.RssItem{
				Title:   "Seed",
				Link:    base + "/seed",
				GUID:    "seed",
				Content: feedstest.ItemContent,
			},
			feedstest.RssItem{
				Title:   "Fresh",
				Link:    base + "/fresh",
				GUID:    "fresh",
				Content: feedstest.ItemContent,
			},
		)),
	)

	refreshed, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(1), refreshed.Ingested)
}

func TestListFeeds_ExposesPollHealthFields(t *testing.T) {
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed-health.xml"
	//nolint:exhaustruct // NotModified false is the zero value
	feedstest.MockWebFetch.Responses[feedURL] = &webfetch.Result{
		Body: []byte(feedstest.RssXML(
			"Health Blog",
			feedstest.RssItem{
				Title:   "Post",
				Link:    base + "/h1",
				GUID:    "h1",
				Content: feedstest.ItemContent,
			},
		)),
		ContentType:  "application/rss+xml",
		FinalURL:     feedURL,
		ETag:         `"v1"`,
		LastModified: "Wed, 21 Oct 2015 07:28:00 GMT",
	}

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	found := waitForFeedPollHealth(t, client, created.Feed.Id)
	assert.Equal(t, int32(0), found.ConsecutiveFailures)

	feedstest.MockWebFetch.Errs[feedURL] = assert.AnError
	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.Error(t, err)

	list, err := client.ListFeeds(
		context.Background(), &feedsv1.ListFeedsRequest{},
	)
	require.NoError(t, err)
	found = findFeed(list.Feeds, created.Feed.Id)
	require.NotNil(t, found)
	assert.Contains(t, found.LastError, assert.AnError.Error())
	assert.Equal(t, int32(1), found.ConsecutiveFailures)
}

func findFeed(feeds []*feedsv1.Feed, id string) *feedsv1.Feed {
	for _, f := range feeds {
		if f.Id == id {
			return f
		}
	}
	return nil
}

func TestUpdateFeed_Success(t *testing.T) {
	feedURL := feedstest.UniqueBlogBase() + "/feed.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML("Old Title")),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)

	_, err = client.UpdateFeed(
		context.Background(),
		&feedsv1.UpdateFeedRequest{
			FeedId: created.Feed.Id, Title: "New Title",
		},
	)
	require.NoError(t, err)

	list, err := client.ListFeeds(
		context.Background(), &feedsv1.ListFeedsRequest{},
	)
	require.NoError(t, err)
	var found *feedsv1.Feed
	for _, f := range list.Feeds {
		if f.Id == created.Feed.Id {
			found = f
		}
	}
	require.NotNil(t, found)
	assert.Equal(t, "New Title", found.Title)
}

func TestUpdateFeed_NotFound(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.UpdateFeed(
		context.Background(),
		&feedsv1.UpdateFeedRequest{
			FeedId: uuid.NewString(), Title: "Whatever",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestDeleteFeed_Success(t *testing.T) {
	feedURL := feedstest.UniqueBlogBase() + "/feed.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML("Delete Me")),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)

	_, err = client.DeleteFeed(
		context.Background(),
		&feedsv1.DeleteFeedRequest{FeedId: created.Feed.Id},
	)
	require.NoError(t, err)

	_, err = client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestDeleteFeed_NotFound(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.DeleteFeed(
		context.Background(),
		&feedsv1.DeleteFeedRequest{FeedId: uuid.NewString()},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestCreateFeed_Email_Success(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	resp, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Kind: feedsv1.FeedKind_FEED_KIND_EMAIL, Title: "My Newsletter",
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "email", resp.Feed.SourceType)
	assert.Equal(t, "My Newsletter", resp.Feed.Title)
	assert.Contains(t, resp.Feed.InboundAddress, "@mail.example.com")
}

func TestCreateFeed_Email_URLMustBeEmpty(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Kind: feedsv1.FeedKind_FEED_KIND_EMAIL,
			Url:  "https://example.com/feed.xml",
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

// createItem imports one feed with a single item and returns its item ID.
func createItem(t *testing.T, client feedsv1connect.FeedServiceClient) string {
	t.Helper()
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Item Blog",
			feedstest.RssItem{
				Title:   "Post",
				Link:    base + "/one",
				GUID:    "guid-" + uuid.NewString(),
				Content: feedstest.ItemContent,
			},
		)),
	)

	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	for _, item := range items.Items {
		if item.FeedId == created.Feed.Id {
			return item.Id
		}
	}
	t.Fatal("created item not found")
	return ""
}

// createItemAndFeed is createItem plus the feed ID.
func createItemAndFeed(
	t *testing.T, client feedsv1connect.FeedServiceClient,
) (string, string) {
	t.Helper()
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Item Blog",
			feedstest.RssItem{
				Title:   "Post",
				Link:    base + "/one",
				GUID:    "guid-" + uuid.NewString(),
				Content: feedstest.ItemContent,
			},
		)),
	)

	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	for _, item := range items.Items {
		if item.FeedId == created.Feed.Id {
			return item.Id, created.Feed.Id
		}
	}
	t.Fatal("created item not found")
	return "", ""
}

func TestUpdateItem_MarkRead(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	itemID := createItem(t, client)

	read := true
	resp, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{ItemId: itemID, Read: &read},
	)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Item.ReadAt)
}

func TestUpdateItem_MarkUnread(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	itemID := createItem(t, client)

	read := true
	_, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{ItemId: itemID, Read: &read},
	)
	require.NoError(t, err)

	unread := false
	resp, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{ItemId: itemID, Read: &unread},
	)
	require.NoError(t, err)
	assert.Empty(t, resp.Item.ReadAt)
}

func TestUpdateItem_Bookmarked(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	itemID := createItem(t, client)

	bookmarked := true
	resp, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{
			ItemId: itemID, Bookmarked: &bookmarked,
		},
	)
	require.NoError(t, err)
	assert.True(t, resp.Item.Bookmarked)
}

func TestListFeedItems_ExcludesDismissed(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	itemID := createItem(t, client)

	_, err := client.RecordItemSignal(
		context.Background(),
		&feedsv1.RecordItemSignalRequest{
			ItemId: itemID, Kind: feedsv1.ItemSignalKind_ITEM_SIGNAL_KIND_DISMISSED,
		},
	)
	require.NoError(t, err)

	resp, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	for _, item := range resp.Items {
		assert.NotEqual(t, itemID, item.Id, "dismissed item must not be listed")
	}
}

func TestListFeedItems_BookmarkedOnly(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	itemID := createItem(t, client)

	bookmarkedOnly := true
	resp, err := client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{BookmarkedOnly: &bookmarkedOnly},
	)
	require.NoError(t, err)
	assert.NotContains(
		t,
		itemIDs(resp.Items),
		itemID,
		"unbookmarked item must not be listed when bookmarked_only",
	)

	bookmarked := true
	_, err = client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{
			ItemId: itemID, Bookmarked: &bookmarked,
		},
	)
	require.NoError(t, err)

	resp, err = client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{BookmarkedOnly: &bookmarkedOnly},
	)
	require.NoError(t, err)
	assert.Contains(
		t,
		itemIDs(resp.Items),
		itemID,
		"bookmarked item is listed when bookmarked_only",
	)
}

// The test DB is shared across the package, so counts are relative.
func TestListFeedItems_Pagination(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	createItem(t, client)
	createItem(t, client)
	createItem(t, client)

	all, err := client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{Limit: pagination.MaxLimit},
	)
	require.NoError(t, err)
	total := len(all.Items)
	require.GreaterOrEqual(t, total, 3)

	resp, err := client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{Limit: int32(total - 1)},
	)
	require.NoError(t, err)
	assert.Len(t, resp.Items, total-1)
	assert.True(t, resp.HasMore)

	resp, err = client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{Limit: int32(total)},
	)
	require.NoError(t, err)
	assert.Len(t, resp.Items, total)
	assert.False(t, resp.HasMore)
}

// TestListFeedItems_FeedIDFilter: feed_id restricts results to one feed.
func TestListFeedItems_FeedIDFilter(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	itemA, feedA := createItemAndFeed(t, client)
	itemB, feedB := createItemAndFeed(t, client)
	require.NotEqual(t, feedA, feedB)

	resp, err := client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{
			Limit: pagination.MaxLimit, FeedId: &feedA,
		},
	)
	require.NoError(t, err)
	assert.Contains(t, itemIDs(resp.Items), itemA)
	assert.NotContains(t, itemIDs(resp.Items), itemB)
	for _, item := range resp.Items {
		assert.Equal(t, feedA, item.FeedId)
	}
}

func itemIDs(items []*feedsv1.Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Id
	}
	return out
}

func TestUpdateItem_InvalidID(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	read := true
	_, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{
			ItemId: "not-a-uuid", Read: &read,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestUpdateItem_NotFound(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	read := true
	_, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{
			ItemId: uuid.NewString(), Read: &read,
		},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

// TestGetFeedItem_NotFound: an item deleted after listing maps to
// CodeNotFound.
func TestGetFeedItem_NotFound(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.GetFeedItem(
		context.Background(),
		&feedsv1.GetFeedItemRequest{ItemId: uuid.NewString()},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

// TestUpdateItem_ReadProgressClampsAndMonotonic: clamped to [0,100], never
// lowered.
func TestUpdateItem_ReadProgressClampsAndMonotonic(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	itemID := createItem(t, client)

	over := int32(150)
	resp, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{
			ItemId: itemID, ReadProgressPct: &over,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(100), resp.Item.ReadProgressPct)

	under := int32(-10)
	resp, err = client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{
			ItemId: itemID, ReadProgressPct: &under,
		},
	)
	require.NoError(t, err)
	// Clamped to 0, but GREATEST against the existing 100 keeps it at 100.
	assert.Equal(t, int32(100), resp.Item.ReadProgressPct)
}

// TestGetFeedStats_Basic: item count and read rate aggregate per feed.
func TestGetFeedStats_Basic(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Stats Blog",
			feedstest.RssItem{
				Title:   "Post One",
				Link:    base + "/one",
				GUID:    "guid-1",
				Content: feedstest.ItemContent,
			},
		)),
	)

	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	read := true
	items, err := client.ListFeedItems(
		context.Background(), &feedsv1.ListFeedItemsRequest{},
	)
	require.NoError(t, err)
	var itemID string
	for _, item := range items.Items {
		if item.FeedId == created.Feed.Id {
			itemID = item.Id
		}
	}
	require.NotEmpty(t, itemID)
	_, err = client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{ItemId: itemID, Read: &read},
	)
	require.NoError(t, err)

	stats, err := client.GetFeedStats(
		context.Background(), &feedsv1.GetFeedStatsRequest{},
	)
	require.NoError(t, err)

	var found *feedsv1.FeedStats
	for _, s := range stats.Stats {
		if s.FeedId == created.Feed.Id {
			found = s
		}
	}
	require.NotNil(t, found)
	assert.Equal(t, int32(1), found.ItemCount)
	assert.InDelta(t, 1.0, found.ReadRate, 0.001)
}

func TestRefreshFeed_EmailFeed_NoOp(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{
			Kind: feedsv1.FeedKind_FEED_KIND_EMAIL, Title: "Refresh No-op",
		},
	)
	require.NoError(t, err)

	resp, err := client.RefreshFeed(
		context.Background(),
		&feedsv1.RefreshFeedRequest{FeedId: created.Feed.Id},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(0), resp.Ingested)
}

// listFeedWithBody creates a one-item RSS feed with a large body.
func listFeedWithBody(t *testing.T, body string) (
	feedsv1connect.FeedServiceClient, *feedsv1.Item,
) {
	t.Helper()
	base := feedstest.UniqueBlogBase()
	feedURL := base + "/feed-body.xml"
	feedstest.MockWebFetch.SetBody(
		feedURL,
		"application/rss+xml",
		[]byte(feedstest.RssXML(
			"Body Blog",
			feedstest.RssItem{
				Title:   "Big Post",
				Link:    base + "/big",
				GUID:    uuid.NewString(),
				Content: body,
			},
		)),
	)

	client := feedstest.NewFeedsClient(t)
	created, err := client.CreateFeed(
		context.Background(),
		&feedsv1.CreateFeedRequest{Url: feedURL},
	)
	require.NoError(t, err)
	feedstest.WaitForFeedImport(t, client, created.Feed.Id)

	items, err := client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{
			FeedId: proto.String(created.Feed.Id),
		},
	)
	require.NoError(t, err)
	require.Len(t, items.Items, 1)
	return client, items.Items[0]
}

// A list read must never carry content_html, or every page drags every
// article body out of Postgres.
func TestListFeedItems_OmitsArticleBody(t *testing.T) {
	body := "<p>" + strings.Repeat("egress ", 5000) + "</p>"
	client, item := listFeedWithBody(t, body)

	assert.Empty(t, item.ContentHtml, "list responses must not carry the body")
	assert.True(t, item.HasContent, "but must still report that a body exists")

	full, err := client.GetFeedItem(
		context.Background(),
		&feedsv1.GetFeedItemRequest{ItemId: item.Id},
	)
	require.NoError(t, err)
	assert.Contains(t, full.Item.ContentHtml, "egress")
	assert.True(t, full.Item.HasContent)
}

// UpdateItem fires on every scroll tick, so it must not carry the body either.
func TestUpdateItem_OmitsArticleBody(t *testing.T) {
	client, item := listFeedWithBody(t, "<p>"+strings.Repeat("scroll ", 2000)+"</p>")

	updated, err := client.UpdateItem(
		context.Background(),
		&feedsv1.UpdateItemRequest{
			ItemId:          item.Id,
			ReadProgressPct: proto.Int32(42),
		},
	)
	require.NoError(t, err)
	assert.Empty(t, updated.Item.ContentHtml)
	assert.True(t, updated.Item.HasContent)
	assert.Equal(t, int32(42), updated.Item.ReadProgressPct)
}

// A body-less item reports HasContent=false, distinguishing "nothing stored"
// from "not loaded yet".
func TestFeedItem_NoBodyReportsHasContentFalse(t *testing.T) {
	client, seeded := listFeedWithBody(t, "<p>seed</p>")

	// Inserted directly: ingest paths mark body-less items with ingest_error.
	var itemID string
	err := feedstest.DB.QueryRow(context.Background(), `
		INSERT INTO feeds.items (feed_id, guid, title, source_url, content_html)
		VALUES ($1, $2, 'Bodyless Post', 'https://example.com/bodyless', '')
		RETURNING id
	`, seeded.FeedId, uuid.NewString()).Scan(&itemID)
	require.NoError(t, err)

	items, err := client.ListFeedItems(
		context.Background(),
		&feedsv1.ListFeedItemsRequest{
			FeedId: proto.String(seeded.FeedId),
		},
	)
	require.NoError(t, err)
	var listed *feedsv1.Item
	for _, item := range items.Items {
		if item.Id == itemID {
			listed = item
		}
	}
	require.NotNil(t, listed)
	assert.False(t, listed.HasContent)

	full, err := client.GetFeedItem(
		context.Background(),
		&feedsv1.GetFeedItemRequest{ItemId: itemID},
	)
	require.NoError(t, err)
	assert.Empty(t, full.Item.ContentHtml)
	assert.False(t, full.Item.HasContent)
}

func TestGetFeedItem_InvalidID(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.GetFeedItem(
		context.Background(),
		&feedsv1.GetFeedItemRequest{ItemId: "not-a-uuid"},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestGetFeedItem_UnknownItem_NotFound(t *testing.T) {
	client := feedstest.NewFeedsClient(t)
	_, err := client.GetFeedItem(
		context.Background(),
		&feedsv1.GetFeedItemRequest{ItemId: uuid.NewString()},
	)
	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}
