// Package http serves the API of Books.
package http

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/apps/books/api/internal/services/gatewaykeys"
	"tools.xdoubleu.com/apps/books/api/internal/services/kobokeys"
	"tools.xdoubleu.com/apps/books/api/internal/services/positions"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
	"tools.xdoubleu.com/common/api/rest"
)

// Scan tells how far looking the catalogue up is, and when it last finished.
type Scan func() ScanState

// Handler serves someone's own library, and the catalogue behind all of them.
type Handler struct {
	services *services.Services
	scan     Scan
	errors   rest.Errors
}

// New returns the handler on the services' rules.
func New(s *services.Services, scan Scan, logger *slog.Logger) *Handler {
	var known []rest.Status
	for status, errs := range map[int][]error{
		http.StatusNotFound: {
			services.ErrProposalNotFound, services.ErrExternalNotFound,
		},
		http.StatusForbidden: {
			services.ErrInvalidUploadID, services.ErrAdminRequired,
		},
		http.StatusConflict:              {services.ErrUploadMissing},
		http.StatusRequestEntityTooLarge: {services.ErrFileTooLarge},
		http.StatusUnprocessableEntity: {
			services.ErrDerivedTag, services.ErrEmptyTag, services.ErrInvalidShelf,
			services.ErrInvalidReadingSource, positions.ErrInvalidPhysicalCopy,
			services.ErrInvalidFormat, services.ErrUnrecognizedBook,
			services.ErrUnknownSources, services.ErrMetadataRequired,
			services.ErrISBNLength, services.ErrISBNDigits,
			services.ErrSeriesNameRequired, kobokeys.ErrKoboKey, gatewaykeys.ErrGatewayKey,
		},
	} {
		for _, err := range errs {
			known = append(known, rest.Status{Err: err, Status: status})
		}
	}
	return &Handler{
		services: s, scan: scan, errors: rest.NewErrors(logger, known...),
	}
}

// Owned adds the routes that act on the visitor's own library.
func (h *Handler) Owned(api huma.API) {
	huma.Get(api, "/books/library", h.library)
	huma.Post(api, "/books/library", h.add, noContent)
	huma.Get(api, "/books/search", h.search)
	huma.Get(api, "/books/external", h.searchExternal)
	huma.Get(api, "/books/external/{provider}/{id}", h.external)
	huma.Get(api, "/books/progress", h.finishes)
	huma.Post(api, "/books/import", h.importCSV)

	const book = "/books/library/{id}"
	huma.Delete(api, book, h.remove, noContent)
	huma.Put(api, book+"/status", h.setStatus, noContent)
	huma.Put(api, book+"/finished", h.setFinished, noContent)
	huma.Put(api, book+"/progress", h.setProgress, noContent)
	huma.Put(api, book+"/tags/{name}", h.tag, noContent)
	huma.Delete(api, book+"/tags/{name}", h.untag, noContent)
	huma.Get(api, book+"/reading", h.reading)
	huma.Put(api, book+"/reading", h.setReading, noContent)
	huma.Get(api, book+"/copy", h.copy)
	huma.Put(api, book+"/copy", h.setCopy, noContent)
	huma.Get(api, book+"/content", h.content)
	huma.Get(api, book+"/file", h.file)
	huma.Get(api, book+"/kepub", h.kepub)
	huma.Post(api, book+"/kepub", h.convert, accepted)
	huma.Put(api, book+"/kobo-sync", h.koboSync, noContent)
	huma.Delete(api, book+"/kobo-sync", h.koboUnsync, noContent)

	const series = "/books/series/{name}"
	huma.Get(api, "/books/series", h.allSeries)
	huma.Get(api, series, h.series)
	huma.Put(api, series, h.addSeries, noContent)
	huma.Put(api, series+"/drop", h.dropSeries, noContent)
	huma.Delete(api, series+"/drop", h.undropSeries, noContent)
	huma.Put(api, series+"/not-a-series", h.notASeries, noContent)
	huma.Delete(api, series+"/not-a-series", h.aSeries, noContent)

	huma.Post(api, "/books/shelves", h.addShelf, noContent)
	huma.Put(api, "/books/shelves/{name}", h.renameShelf)
	huma.Delete(api, "/books/shelves/{name}", h.removeShelf)
	huma.Put(api, "/books/tags/{name}", h.renameTag)
	huma.Delete(api, "/books/tags/{name}", h.removeTag)

	huma.Post(api, "/books/uploads", h.upload, created)
	huma.Post(api, "/books/uploads/finished", h.uploaded)
	huma.Get(api, "/books/kobo/devices", h.devices)
	huma.Post(api, "/books/kobo/key", h.startKoboKey)
	huma.Post(api, "/books/kobo/key/finish", h.finishKoboKey)
	huma.Post(api, "/books/kobo-gateway/key", h.startKoboGatewayKey)
	huma.Post(api, "/books/kobo-gateway/key/finish", h.finishKoboGatewayKey)
	huma.Delete(api, "/books/kobo/devices/{id}", h.disconnect, noContent)

	const device = "/books/kobo/devices/{id}"
	huma.Get(api, device+"/log", h.koboLog)
	huma.Delete(api, device+"/log", h.clearLog, noContent)
	huma.Put(api, device+"/logging", h.startLogging, noContent)
	huma.Delete(api, device+"/logging", h.stopLogging, noContent)
}

// Managed adds the routes on the catalogue that everyone shares, for its admins.
func (h *Handler) Managed(api huma.API) {
	const book = "/books/catalog/books/{id}"
	huma.Get(api, "/books/catalog/books", h.catalogBooks)
	huma.Put(api, book, h.edit, noContent)
	huma.Get(api, book+"/sources", h.sources)
	huma.Post(api, book+"/sources", h.applySource, noContent)
	huma.Post(api, book+"/choice", h.choose, noContent)
	huma.Get(api, "/books/catalog/duplicates", h.duplicates)
	huma.Post(api, "/books/catalog/merges", h.merge)
	huma.Get(api, "/books/catalog/proposals", h.proposals)
	huma.Get(api, "/books/catalog/scan", h.scanState)
	huma.Post(api, "/books/catalog/scan", h.startScan, accepted)
	huma.Delete(api, "/books/catalog/scan", h.stopScan, noContent)
	huma.Get(api, "/books/catalog/stats", h.stats)
	huma.Post(api, "/books/storage/scan", h.startStorageScan, accepted)
}

type answer[T any] struct{ Body T }

type answers[T any] struct {
	Body []T `nullable:"false"`
}

func created(op *huma.Operation)   { op.DefaultStatus = http.StatusCreated }
func accepted(op *huma.Operation)  { op.DefaultStatus = http.StatusAccepted }
func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

func user(ctx context.Context) *shareddomain.User {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
}

// visitor is who sent the request; the gate lets nobody through without.
func visitor(ctx context.Context) string { return user(ctx).ID }

// Path is the address of one book of the catalogue, or of one device.
type Path struct {
	ID string `path:"id"`
}

// Named is the address of something that has only a name.
type Named struct {
	Name string `path:"name" maxLength:"500"`
}

// idOf reads an ID from a request. One that is none finds nothing, like any other
// unknown ID.
func idOf(raw string) uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil
	}
	return id
}

// done answers a change with nothing, or with what went wrong.
func (h *Handler) done(ctx context.Context, err error) (*struct{}, error) {
	if err != nil {
		return nil, h.errors.Answer(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

// one answers with a single thing, or with what went wrong.
func one[In, Out any](
	ctx context.Context, h *Handler, convert func(In) Out,
) func(In, error) (*answer[Out], error) {
	return func(got In, err error) (*answer[Out], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &answer[Out]{Body: convert(got)}, nil
	}
}

// many answers with a list, or with what went wrong.
func many[In, Out any](
	ctx context.Context, h *Handler, convert func(In) Out,
) func([]In, error) (*answers[Out], error) {
	return func(got []In, err error) (*answers[Out], error) {
		if err != nil {
			return nil, h.errors.Answer(ctx, err)
		}
		return &answers[Out]{Body: listOf(got, convert)}, nil
	}
}

// listOf converts a list, which is never null in an answer.
func listOf[In, Out any](got []In, convert func(In) Out) []Out {
	out := make([]Out, 0, len(got))
	for _, item := range got {
		out = append(out, convert(item))
	}
	return out
}
