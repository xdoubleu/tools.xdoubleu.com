package books

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
	booksserver "tools.xdoubleu.com/apps/books/api/inbound/web"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/rest"
)

// Standalone is Books in a program of its own: only the plain HTTP API and the
// files of books, without what the old server still serves.
type Standalone struct{ *Books }

// Settings are what Books needs of others.
type Settings struct {
	R2AccountID     string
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
		R2AccountID:     s.R2AccountID,
		R2AccessKeyID:   s.R2AccessKeyID,
		R2SecretKey:     s.R2SecretKey,
		R2Bucket:        s.R2Bucket,
		HardcoverAPIKey: s.HardcoverAPIKey,
	}
	return Standalone{New(ctx, nil, logger, cfg, db)}
}

// Routes adds the plain HTTP API and the files of books.
func (s Standalone) Routes(prefix string, r *gate.Router) {
	s.api(r)
	booksserver.New(s.services, s.kobo, s.Logger).RegisterFiles(prefix, r)
}

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	return s.api(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Books")
	handler := bookshttp.New(s.services, s.scanState, s.Logger)
	handler.Owned(api.On(r.Users()))
	handler.Managed(api.On(r))
	return api
}

func (s Standalone) scanState() (bool, *time.Time) {
	return s.jobQueue.FetchState(s.resyncBooksJob.ID())
}
