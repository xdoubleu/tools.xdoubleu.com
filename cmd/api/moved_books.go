package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/google/uuid"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/httpclient"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/gate"
)

const booksURL = "https://books.xdoubleu.com"

// movedBooks is what the home page, the weekly mail, Taste, Learning paths and
// programs such as Claude still read of Books here, from Books' own database. None
// of its jobs runs here: one deletes files that this server's database doesn't know.
type movedBooks struct {
	movedApp

	books   *books.Books
	account func(ctx context.Context, userID string) (string, error)
	// address is where Kobos sync now.
	address string
}

func newMovedBooks(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) movedBooks {
	app := books.New(ctx, authService, logger, cfg, ownDB(logger, cfg.BooksDBDsn, db))
	account := accountIn(db)
	return movedBooks{
		movedApp: movedApp{
			App: app, MCPToolProvider: app.ToolsFor(account),
			migrate: cfg.BooksDBDsn == "",
		},
		books: app, account: account, address: booksURL,
	}
}

// Routes passes Kobos on that still sync here, and serves the covers that pages of
// other apps show.
func (b movedBooks) Routes(prefix string, r *gate.Router) {
	b.books.Covers(prefix, r)
	r.Public("only passes on to Books, which checks the device's secret").Handle(
		"/"+prefix+"/kobo/", b.passOn())
}

func (b movedBooks) passOn() http.Handler {
	to, err := url.Parse(b.address)
	if err != nil {
		panic(err)
	}
	//nolint:exhaustruct // the other settings are optional
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(to)
			// A Kobo has no session here, and what a browser has is not for Books.
			r.Out.Header.Del("Cookie")
		},
		Transport: httpclient.Instrument("books", &http.Client{}).Transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// Without the address: that holds the device's secret.
			var failed *url.Error
			if errors.As(err, &failed) {
				err = failed.Err
			}
			b.books.Logger.WarnContext(r.Context(), "Books doesn't answer a Kobo",
				slog.Any("error", err))
			w.WriteHeader(http.StatusBadGateway)
		},
	}
}

// ListCurrentlyReading returns what userID reads, for the home page. Someone without
// a Pocket ID account has nothing in Books.
func (b movedBooks) ListCurrentlyReading(
	ctx context.Context, userID string, limit int,
) ([]books.ReadingBook, error) {
	account, err := b.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return b.books.ListCurrentlyReading(ctx, account, limit)
}

// ListConsumption returns what userID read, for Taste.
func (b movedBooks) ListConsumption(
	ctx context.Context, userID string,
) ([]consumption.Event, error) {
	account, err := b.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return b.books.ListConsumption(ctx, account)
}

// ListBacklog returns what userID still wants to read, for Taste.
func (b movedBooks) ListBacklog(
	ctx context.Context, userID string,
) ([]consumption.BacklogItem, error) {
	account, err := b.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return b.books.ListBacklog(ctx, account)
}

// FindBook looks a recommended book up, for Taste.
func (b movedBooks) FindBook(
	ctx context.Context, userID, title, author string,
) (*consumption.CatalogMatch, error) {
	account, err := b.account(ctx, userID)
	if err != nil && !errors.Is(err, errNotLinked) {
		return nil, err
	}
	return b.books.FindBook(ctx, account, title, author)
}

// WantBook adds a recommended book to userID's list, for Taste.
func (b movedBooks) WantBook(ctx context.Context, userID, ref string) error {
	account, err := b.account(ctx, userID)
	if err != nil {
		return err
	}
	return b.books.WantBook(ctx, account, ref)
}

// MarkBookSeen says that userID read a recommended book, for Taste.
func (b movedBooks) MarkBookSeen(
	ctx context.Context, userID, ref string, seen consumption.Seen,
) error {
	account, err := b.account(ctx, userID)
	if err != nil {
		return err
	}
	return b.books.MarkBookSeen(ctx, account, ref, seen)
}

// GetLibraryBookByID returns a book that userID linked in Learning paths.
func (b movedBooks) GetLibraryBookByID(
	ctx context.Context, userID string, bookID uuid.UUID,
) (*books.LibraryBook, error) {
	account, err := b.account(ctx, userID)
	if err != nil {
		return nil, err
	}
	return b.books.GetLibraryBookByID(ctx, account, bookID)
}

// EnsureLibraryBook adds a book that userID linked in Learning paths.
func (b movedBooks) EnsureLibraryBook(
	ctx context.Context, userID, provider, providerID, shelf string,
) (uuid.UUID, error) {
	account, err := b.account(ctx, userID)
	if err != nil {
		return uuid.Nil, err
	}
	return b.books.EnsureLibraryBook(ctx, account, provider, providerID, shelf)
}
