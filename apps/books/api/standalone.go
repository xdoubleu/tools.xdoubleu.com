package books

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
	booksserver "tools.xdoubleu.com/apps/books/api/inbound/web"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/rest"
)

// Standalone is Books in a program of its own: only the plain HTTP API, the files
// of books and the sync of Kobos, without what the old server still serves.
type Standalone struct{ *Books }

// webURL is where a Kobo finds the books it is told of.
const webURL = "https://books.xdoubleu.com"

// Settings are what Books needs of others.
type Settings struct {
	R2Endpoint      string
	R2AccessKeyID   string
	R2SecretKey     string
	R2Bucket        string
	HardcoverAPIKey string
}

// NewStandalone returns Books for a program of its own.
func NewStandalone(
	ctx context.Context, logger *slog.Logger, db postgres.DB, s Settings,
) Standalone {
	//nolint:exhaustruct // the old server needs the other settings
	cfg := config.Config{
		// Always, so that an address someone typed can't lead into our own network.
		Env:             config.ProdEnv,
		APIURL:          webURL,
		R2Endpoint:      s.R2Endpoint,
		R2AccessKeyID:   s.R2AccessKeyID,
		R2SecretKey:     s.R2SecretKey,
		R2Bucket:        s.R2Bucket,
		HardcoverAPIKey: s.HardcoverAPIKey,
	}
	return Standalone{New(ctx, nil, logger, cfg, db)}
}

// DirectPath is where Kobos sync. The secret in the address says whose it is.
func (s Standalone) DirectPath() string { return "/books/kobo/" }

// Start adds every job, the memory-heavy ones too (deploy.app.yml gives it room).
func (s Standalone) Start() error {
	return errors.Join(s.Books.Start(), s.StartWorkers())
}

// Routes adds the plain HTTP API, the files of books and the sync of Kobos.
func (s Standalone) Routes(prefix string, r *gate.Router) {
	s.api(r)
	booksserver.New(s.services, s.kobo, s.Logger).Register(prefix, r)
}

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	api := rest.New("Books")
	r := gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)
	handler := bookshttp.New(s.services, s.scanState, s.Logger)
	handler.Owned(api.On(r.Users()))
	handler.Managed(api.On(r))
	on := api.On(r.SignedIn("an app that needs Books"))
	handler.ForApps(on)
	s.apps(on)
	return api.Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Books")
	handler := bookshttp.New(s.services, s.scanState, s.Logger)
	handler.Owned(api.On(r.Users()))
	handler.Managed(api.On(r))
	return api
}

func (s Standalone) scanState() bookshttp.ScanState {
	id := s.resyncBooksJob.ID()
	running, last := s.jobQueue.FetchState(id)
	state := bookshttp.ScanState{
		Running: running, LastRun: last, Processed: nil, Total: nil,
	}
	if processed, total, ok := s.services.WebSocket.Progress(id); ok {
		state.Processed = &processed
		state.Total = &total
	}
	return state
}
