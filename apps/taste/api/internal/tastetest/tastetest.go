// Package tastetest holds what the app's test packages share.
//
//nolint:mnd,goconst,exhaustruct,gochecknoglobals //test fixtures
package tastetest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/apps/taste/api/internal/services"
	tastev1 "tools.xdoubleu.com/gen/taste/v1"
	"tools.xdoubleu.com/gen/taste/v1/tastev1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/kit/api/openrouter"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/consumption"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
	"tools.xdoubleu.com/platform/api/mcptools"
	sharedmocks "tools.xdoubleu.com/platform/api/mocks"
	"tools.xdoubleu.com/platform/api/testhelper"
)

const UserID = "taste-test-user"

//nolint:gochecknoglobals //needed for tests
var (
	DB     postgres.DB
	Cfg    config.Config
	Family *family.Repository
)

// ProfileCalls counts the profile completions asked for.
func (f *FakeLLM) ProfileCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.Requests {
		if r.SchemaName == "taste_profile" {
			n++
		}
	}
	return n
}

// noCatalogs finds nothing in any domain.
func NoCatalogs() taste.Catalogs {
	return taste.Catalogs{
		Books: nil, Movies: nil, Games: nil, Podcasts: nil, Feeds: nil,
		WantBook: nil, WantTitle: nil, SeenBook: nil, SeenTitle: nil,
	}
}

// newLLM answers profile completions with content and candidate completions
// with no picks.
func NewLLM(content string) *FakeLLM {
	//nolint:exhaustruct // the rest start empty
	return &FakeLLM{Content: content}
}

// fakeLLM answers every completion with content, or fails with err; during
// runs while the completion is in flight.
type FakeLLM struct {
	mu       sync.Mutex
	Content  string
	Err      error
	During   func()
	Requests []openrouter.Request
}

func (f *FakeLLM) Complete(
	_ context.Context, req openrouter.Request,
) (*openrouter.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Requests = append(f.Requests, req)
	if req.SchemaName == "taste_candidates" {
		//nolint:exhaustruct // usage is irrelevant here
		return &openrouter.Response{
			Model:   "served/model",
			Content: `{"picks": []}`,
		}, nil
	}
	if f.During != nil {
		f.During()
	}
	if f.Err != nil {
		return nil, f.Err
	}
	//nolint:exhaustruct // usage is irrelevant here
	return &openrouter.Response{Model: "served/model", Content: f.Content}, nil
}

// userSource is app name's fixed events for userID only.
type UserSource struct {
	Name   string
	Events []consumption.Event
	Err    error
}

func (s UserSource) GetName() string { return s.Name }

func (s UserSource) ListConsumption(
	_ context.Context, uid string,
) ([]consumption.Event, error) {
	if uid != UserID {
		return nil, nil
	}
	return s.Events, s.Err
}

// newClient serves the app to an admin, who may read every source.
func NewClient(
	t *testing.T,
	sources ...taste.Source,
) tastev1connect.TasteServiceClient {
	t.Helper()
	return NewClientAs(t, sharedmocks.NewMockedAdminAuthService(UserID), sources...)
}

func NewClientAs(
	t *testing.T,
	authService auth.Service,
	sources ...taste.Source,
) tastev1connect.TasteServiceClient {
	t.Helper()
	a := taste.NewInner(
		context.Background(),
		authService,
		logging.NewNopLogger(),
		Cfg,
		DB,
		Family,
		NewLLM(""),
		nil,
		NoCatalogs(),
		sources...,
	)
	ts := httptest.NewServer(gatetest.BuildMux(a))
	t.Cleanup(ts.Close)
	return tastev1connect.NewTasteServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

//nolint:gochecknoglobals // fixed fixture
var (
	Read = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	Book = consumption.Event{
		Domain: consumption.DomainBooks, ItemID: "b1", Title: "Dune",
		Creator: "Frank Herbert", Tags: []string{"sci-fi"}, At: Read,
		Signal: consumption.StrongPositive, Reason: "rated 5★",
	}
	Game = consumption.Event{
		Domain: consumption.DomainGames, ItemID: "g1", Title: "Outer Wilds",
		Creator: "", Tags: nil, At: time.Time{},
		Signal: consumption.Negative, Reason: "under an hour played",
	}
)

func ShowCode(err error) connect.Code {
	var ce *connect.Error
	if errors.As(err, &ce) {
		return ce.Code()
	}
	return connect.CodeUnknown
}

func AddShow(
	t *testing.T,
	c tastev1connect.TasteServiceClient,
	id int64,
) *tastev1.FavouriteShow {
	t.Helper()
	resp, err := c.AddFavouriteShow(
		context.Background(),
		&tastev1.AddFavouriteShowRequest{ItunesId: id},
	)
	require.NoError(t, err)
	return resp.Favourite
}

const ProfileJSON = `{
	"summary": "You love big ideas in science fiction.",
	"know": ["Space opera"],
	"like": ["Ambitious world-building", "b", "c", "d", "e", "f", "g"],
	"drifting": [],
	"bounce": ["Short survival games"]
}`

func Refresh(c tastev1connect.TasteServiceClient) error {
	_, err := c.RefreshProfile(context.Background(), &tastev1.RefreshProfileRequest{})
	return err
}

// pickLLM writes the profile and proposes two scored picks.
type PickLLM struct{}

func (PickLLM) Complete(
	_ context.Context, req openrouter.Request,
) (*openrouter.Response, error) {
	content := ProfileJSON
	if req.SchemaName == "" {
		content = "1. Hyperion (books, more). 2. Radiolab (podcasts, broaden)."
	}
	if req.SchemaName == "taste_candidates" {
		content = `{"picks": [
			{"domain": "books", "track": "more", "title": "Hyperion",
			 "creator": "Dan Simmons", "year": 1989, "url": "", "why": "Like Dune.",
			 "neighbour": "purist", "score": 88},
			{"domain": "podcasts", "track": "broaden", "title": "Radiolab",
			 "creator": "", "year": 0, "url": "", "why": "Big ideas, by ear.",
			 "neighbour": "explorer", "score": 61}
		]}`
	}
	return &openrouter.Response{
		Model: "served/model", Content: content,
		Citations: []openrouter.Citation{
			{URL: "https://src.example/hyperion", Title: "Hyperion, reviewed"},
		},
		Usage: openrouter.Usage{PromptTokens: 0, CompletionTokens: 0, Cost: 0},
	}, nil
}

// wantedRefs records the refs pickCatalogs' WantBook was given.
//
//nolint:gochecknoglobals // test spy
var WantedRefs []string

// seenRefs records "ref:rating" for each SeenBook call.
//
//nolint:gochecknoglobals // test spy
var SeenRefs []string

func PickCatalogs() taste.Catalogs {
	found := func(title, creator string) *consumption.CatalogMatch {
		return &consumption.CatalogMatch{
			Ref:          "ref-" + title,
			Title:        title,
			Creator:      creator,
			Year:         0,
			ImageURL:     "https://img.example/" + title,
			URL:          "https://cat.example/" + title,
			Known:        false,
			OnMyServices: false,
			Audience:     nil,
		}
	}
	return taste.Catalogs{
		Books: func(
			_ context.Context, _, title, author string,
		) (*consumption.CatalogMatch, error) {
			return found(title, author), nil
		},
		Movies: nil,
		Games:  nil,
		Podcasts: func(
			_ context.Context, _, title string,
		) (*consumption.CatalogMatch, error) {
			return found(title, "WNYC"), nil
		},
		Feeds: nil,
		WantBook: func(_ context.Context, _, ref string) error {
			WantedRefs = append(WantedRefs, ref)
			return nil
		},
		WantTitle: nil,
		SeenBook: func(_ context.Context, _, ref string, seen consumption.Seen) error {
			SeenRefs = append(SeenRefs, fmt.Sprintf("%s:%d", ref, seen.Rating))
			return nil
		},
		SeenTitle: nil,
	}
}

func RecsApp(
	t *testing.T,
	authService auth.Service,
) (*taste.Taste, tastev1connect.TasteServiceClient) {
	t.Helper()
	return RecsAppMail(t, authService, nil)
}

// recsAppMail is recsApp with mail as the new-picks email sender.
func RecsAppMail(
	t *testing.T,
	authService auth.Service,
	mail taste.EmailSender,
) (*taste.Taste, tastev1connect.TasteServiceClient) {
	t.Helper()
	ctx := context.Background()
	tables := []string{"taste.recommendations", "taste.profiles", "taste.preferences"}
	for _, table := range tables {
		_, err := DB.Exec(ctx, "DELETE FROM "+table+" WHERE user_id = $1", UserID)
		require.NoError(t, err)
	}
	cfg := Cfg
	cfg.OpenRouterAPIKey = "test-key"
	a := taste.NewInner(
		context.Background(),
		authService,
		logging.NewNopLogger(),
		cfg,
		DB,
		Family,
		PickLLM{},
		mail,
		PickCatalogs(),
		UserSource{Name: "books", Events: []consumption.Event{Book}, Err: nil},
	)
	ts := httptest.NewServer(gatetest.BuildMux(a))
	t.Cleanup(ts.Close)
	return a, tastev1connect.NewTasteServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

const (
	ShowsUserID      = "taste-shows-test-user"
	ShowsOtherUserID = "taste-shows-test-other-user"
)

//nolint:gochecknoglobals //fixed fake catalog
var Catalog = []services.CatalogShow{
	{
		ID: 1, Title: "Hardcore History", Author: "Dan Carlin",
		ArtworkURL: "https://img.example/1.jpg", FeedURL: "https://feeds.example/1",
		AppleURL: "https://podcasts.apple.com/podcast/id1",
	},
	{
		ID: 2, Title: "History of Rome", Author: "Mike Duncan",
		ArtworkURL: "", FeedURL: "https://feeds.example/x", AppleURL: "",
	},
	{
		ID: 3, Title: "Something else", Author: "",
		ArtworkURL: "", FeedURL: "https://feeds.example/x", AppleURL: "",
	},
}

// fakeITunes serves the fixed catalog.
type FakeITunes struct{}

func (FakeITunes) Search(
	_ context.Context,
	query string,
) ([]services.CatalogShow, error) {
	var out []services.CatalogShow
	for _, s := range Catalog {
		if strings.Contains(strings.ToLower(s.Title), strings.ToLower(query)) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (FakeITunes) Lookup(_ context.Context, id int64) (*services.CatalogShow, error) {
	for _, s := range Catalog {
		if s.ID == id {
			return &s, nil
		}
	}
	return nil, services.ErrShowNotInCatalog
}

// downITunes fails every call.
type DownITunes struct{}

func (DownITunes) Search(context.Context, string) ([]services.CatalogShow, error) {
	return nil, errors.New("itunes down")
}

func (DownITunes) Lookup(context.Context, int64) (*services.CatalogShow, error) {
	return nil, errors.New("itunes down")
}

// newShowsApp is an admin's app over the given iTunes client.
func NewShowsApp(uid string, client services.ShowCatalog) *taste.Taste {
	return taste.NewInner(
		context.Background(),
		sharedmocks.NewMockedAdminAuthService(uid),
		logging.NewNopLogger(),
		Cfg,
		DB,
		Family,
		NewLLM(""),
		nil,
		NoCatalogs(),
	).WithITunes(client)
}

// newShowsClient serves an app acting as uid; the user's favourite shows are
// emptied before and after.
func NewShowsClient(
	t *testing.T,
	uid string,
	client services.ShowCatalog,
) tastev1connect.TasteServiceClient {
	t.Helper()
	clean := func() {
		_, err := DB.Exec(context.Background(),
			"DELETE FROM podcasts.shows WHERE user_id = $1", uid)
		if err != nil {
			t.Fatal(err)
		}
	}
	clean()
	t.Cleanup(clean)
	ts := httptest.NewServer(gatetest.BuildMux(NewShowsApp(uid, client)))
	t.Cleanup(ts.Close)
	return tastev1connect.NewTasteServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(
				http.DefaultClient,
				ts.URL,
				connecthttp.WithReadMaxBytes(0),
			),
		),
	)
}

// MCPUser is an MCP client session against a taste app.
type MCPUser struct {
	t       *testing.T
	session *mcp.ClientSession
}

// NewMCPUser serves a taste app's tools as uid; withAccess sets whether uid may
// open the taste app.
func NewMCPUser(
	t *testing.T,
	uid string,
	withAccess bool,
	sources ...taste.Source,
) MCPUser {
	t.Helper()
	ctx := context.Background()
	a := taste.NewInner(
		ctx, sharedmocks.NewMockedAuthService(uid), logging.NewNopLogger(),
		Cfg, DB, Family, nil, nil,
		taste.Catalogs{
			Books: nil, Movies: nil, Games: nil, Podcasts: nil, Feeds: nil,
			WantBook: nil, WantTitle: nil, SeenBook: nil, SeenTitle: nil,
		},
		sources...,
	)
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	a.RegisterMCPTools(mcptools.NewTools(srv, access.Of("taste")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			//nolint:exhaustruct // only ID and AppAccess matter for the gates
			user := shareddomain.User{ID: uid}
			if withAccess {
				user.AppAccess = []string{"taste"}
			}
			return next(
				context.WithValue(ctx, constants.UserContextKey, user),
				method,
				req,
			)
		}
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	c := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := c.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return MCPUser{t: t, session: session}
}

// Call runs the tool, decoding its result into out; a tool error is returned.
func (u MCPUser) Call(name string, args map[string]any, out proto.Message) error {
	u.t.Helper()
	res, err := u.session.CallTool(
		u.t.Context(), &mcp.CallToolParams{Name: name, Arguments: args},
	)
	require.NoError(u.t, err, name)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(u.t, ok)
	if res.IsError {
		return errors.New(text.Text)
	}
	return protojson.Unmarshal([]byte(text.Text), out)
}

// Setup migrates fresh taste schemas and sets DB, Cfg and Family.
func Setup() {
	Cfg = testhelper.NewTestConfig()
	pool := testhelper.ConnectTestDB(Cfg.DBDsn)
	DB = pool
	Family = family.NewFamilyRepository(pool)

	ctx := context.Background()
	if _, err := DB.Exec(
		ctx, "DROP SCHEMA IF EXISTS taste, podcasts CASCADE",
	); err != nil {
		panic(err)
	}
	// Tests share one database; ensure the family tables exist.
	if _, err := DB.Exec(ctx, `
		CREATE SCHEMA IF NOT EXISTS global;
		CREATE TABLE IF NOT EXISTS global.families (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE IF NOT EXISTS global.family_members (
			user_id TEXT PRIMARY KEY,
			family_id UUID NOT NULL REFERENCES global.families (id) ON DELETE CASCADE,
			joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			display_name TEXT NOT NULL DEFAULT ''
		)`); err != nil {
		panic(err)
	}
	a := taste.New(
		context.Background(),
		sharedmocks.NewMockedAuthService(
			UserID,
		),
		logging.NewNopLogger(),
		Cfg,
		DB,
		Family,
		nil,
		NoCatalogs(),
	)
	if err := a.ApplyMigrations(ctx, pool); err != nil {
		panic(err)
	}
}
