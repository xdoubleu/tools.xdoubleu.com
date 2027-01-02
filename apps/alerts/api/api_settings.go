package alerts

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/apps/alerts/api/internal/services/ingestkeys"
	platformdomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
	"tools.xdoubleu.com/common/api/rest"
)

// IngestKey is where the visitor goes to Pocket ID to make an ingest key.
type IngestKey struct {
	URL string `json:"url"`
}

type ingestKeyAnswer struct{ Body IngestKey }

// IngestKeyToken is the key Pocket ID gave. It is shown once and kept nowhere.
type IngestKeyToken struct {
	Token string `json:"token"`
}

type ingestKeyTokenAnswer struct{ Body IngestKeyToken }

type finishIngestKey struct {
	Body struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
}

func (a *Alerts) settingsRoutes(api huma.API) {
	huma.Post(api, "/settings/ingest-key", a.startIngestKey)
	huma.Post(api, "/settings/ingest-key/finish", a.finishIngestKey)
}

func (a *Alerts) settingsErrors() rest.Errors {
	return rest.NewErrors(a.Logger,
		rest.Status{Err: domain.ErrInvalid, Status: http.StatusUnprocessableEntity},
		rest.Status{Err: ingestkeys.ErrIngestKey, Status: http.StatusUnprocessableEntity},
	)
}

func visitorID(ctx context.Context) string {
	return contexttools.GetValue[platformdomain.User](
		ctx, constants.UserContextKey,
	).ID
}

func (a *Alerts) startIngestKey(
	ctx context.Context, _ *struct{},
) (*ingestKeyAnswer, error) {
	url, err := a.ingestKeys.Start(visitorID(ctx))
	if err != nil {
		return nil, a.settingsErrors().Answer(ctx, err)
	}
	return &ingestKeyAnswer{Body: IngestKey{URL: url}}, nil
}

func (a *Alerts) finishIngestKey(
	ctx context.Context, in *finishIngestKey,
) (*ingestKeyTokenAnswer, error) {
	token, err := a.ingestKeys.Finish(
		ctx, in.Body.State, in.Body.Code, visitorID(ctx),
	)
	if err != nil {
		return nil, a.settingsErrors().Answer(ctx, err)
	}
	return &ingestKeyTokenAnswer{Body: IngestKeyToken{Token: token}}, nil
}
