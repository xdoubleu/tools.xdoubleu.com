package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/httpclient"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/connections"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/gate"
)

const (
	feedsURL = "https://feeds.xdoubleu.com"

	// passOnTimeout covers Feeds fetching the newsletter before it answers.
	passOnTimeout = 30 * time.Second
	// maxNewsletterBytes is more than Resend sends: only who and what, not the text.
	maxNewsletterBytes = 1 << 20
)

// movedFeeds is what the home page, the weekly mail, Taste, Learning paths and
// programs such as Claude still read of Feeds here, from Feeds' own database.
type movedFeeds struct {
	movedApp

	feeds   *feeds.Feeds
	account func(ctx context.Context, userID string) (string, error)
	// inbound is where newsletters go now.
	inbound string
}

func newMovedFeeds(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) movedFeeds {
	// Feeds itself sends its mails, so nothing here has a key for that.
	app := feeds.New(ctx, authService, logger, cfg,
		ownDB(logger, cfg.FeedsDBDsn, db), connections.NewClient("", ""))
	account := accountIn(db)
	return movedFeeds{
		movedApp: movedApp{
			App: app, MCPToolProvider: app.ToolsFor(account),
			migrate: cfg.FeedsDBDsn == "",
		},
		feeds: app, account: account, inbound: feedsURL + "/email/inbound",
	}
}

// Routes passes newsletters on that still come in here. Feeds checks the signature,
// so they go as they came.
func (f movedFeeds) Routes(prefix string, r *gate.Router) {
	r.Public("only passes on to Feeds, which checks the signature").HandleFunc(
		"POST /"+prefix+"/email/inbound", f.passOn)
}

func (f movedFeeds) passOn(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Svix-Signature") == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxNewsletterBytes))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), passOnTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, f.inbound, bytes.NewReader(body))
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	for _, name := range []string{
		"Content-Type", "Svix-Id", "Svix-Timestamp", "Svix-Signature",
	} {
		req.Header.Set(name, r.Header.Get(name))
	}
	res, err := httpclient.Instrument("feeds", &http.Client{}).Do(req)
	if err != nil {
		// The sender tries again later.
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	w.WriteHeader(res.StatusCode)
}

// BuildTodayUnread returns what userID has to read, for the home page. Someone
// without a Pocket ID account has nothing in Feeds.
func (f movedFeeds) BuildTodayUnread(
	ctx context.Context, userID string, limit int32,
) (int, []feeds.TodayItem, error) {
	account, err := f.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	return f.feeds.BuildTodayUnread(ctx, account, limit)
}

// ListConsumption returns what userID read, for Taste.
func (f movedFeeds) ListConsumption(
	ctx context.Context, userID string,
) ([]consumption.Event, error) {
	account, err := f.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.feeds.ListConsumption(ctx, account)
}

// FindSource looks a recommended site up, for Taste.
func (f movedFeeds) FindSource(
	ctx context.Context, userID, title, siteURL string,
) (*consumption.CatalogMatch, error) {
	account, err := f.account(ctx, userID)
	if err != nil && !errors.Is(err, errNotLinked) {
		return nil, err
	}
	return f.feeds.FindSource(ctx, account, title, siteURL)
}

// GetItemByID returns an item that userID linked in Learning paths.
func (f movedFeeds) GetItemByID(
	ctx context.Context, userID string, itemID uuid.UUID,
) (*feeds.SharedItem, error) {
	account, err := f.account(ctx, userID)
	if err != nil {
		return nil, err
	}
	return f.feeds.GetItemByID(ctx, account, itemID)
}
