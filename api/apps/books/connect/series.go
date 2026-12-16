package connect

import (
	"context"
	"strings"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/apps/books/internal/protomap"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
	sharedmodels "tools.xdoubleu.com/internal/models"
)

func (h *Handler) GetSeries(
	ctx context.Context,
	req *booksv1.GetSeriesRequest,
) (*booksv1.GetSeriesResponse, error) {
	user := contexttools.GetValue[sharedmodels.User](ctx, constants.UserContextKey)
	if user == nil {
		return nil, connect.NewError(
			connect.CodeUnauthenticated,
			"unauthorized",
		)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, connect.NewError(
			connect.CodeInvalidArgument,
			"series name is required",
		)
	}

	view, err := h.services.Books.GetSeries(ctx, user.ID, name)
	if err != nil {
		return nil, mapError(err)
	}
	return protomap.SeriesResponse(view, h.coverBaseURL), nil
}

// seriesName is the trimmed series name of a request, or an error reply.
func seriesName(ctx context.Context, name string) (string, string, error) {
	user := caller(ctx)
	if user == nil {
		return "", "", connect.NewError(connect.CodeUnauthenticated, "unauthorized")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", connect.NewError(
			connect.CodeInvalidArgument,
			"series name is required",
		)
	}
	return user.ID, name, nil
}

func (h *Handler) ListSeries(
	ctx context.Context,
	_ *booksv1.ListSeriesRequest,
) (*booksv1.ListSeriesResponse, error) {
	user := caller(ctx)
	if user == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, "unauthorized")
	}
	series, err := h.services.Books.ListSeries(ctx, user.ID)
	if err != nil {
		return nil, mapError(err)
	}
	return protomap.ListSeriesResponse(series), nil
}

func (h *Handler) AddSeries(
	ctx context.Context,
	req *booksv1.AddSeriesRequest,
) (*booksv1.AddSeriesResponse, error) {
	userID, name, err := seriesName(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	if err = h.services.Books.AddSeries(ctx, userID, name); err != nil {
		return nil, mapError(err)
	}
	return &booksv1.AddSeriesResponse{}, nil
}

func (h *Handler) DropSeries(
	ctx context.Context,
	req *booksv1.DropSeriesRequest,
) (*booksv1.DropSeriesResponse, error) {
	userID, name, err := seriesName(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	if err = h.services.Books.DropSeries(ctx, userID, name); err != nil {
		return nil, mapError(err)
	}
	return &booksv1.DropSeriesResponse{}, nil
}

func (h *Handler) UndoDropSeries(
	ctx context.Context,
	req *booksv1.UndoDropSeriesRequest,
) (*booksv1.UndoDropSeriesResponse, error) {
	userID, name, err := seriesName(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	if err = h.services.Books.UndoDropSeries(ctx, userID, name); err != nil {
		return nil, mapError(err)
	}
	return &booksv1.UndoDropSeriesResponse{}, nil
}

func (h *Handler) SetSeriesNotASeries(
	ctx context.Context,
	req *booksv1.SetSeriesNotASeriesRequest,
) (*booksv1.SetSeriesNotASeriesResponse, error) {
	userID, name, err := seriesName(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	if err = h.services.Books.SetSeriesNotASeries(
		ctx, userID, name, req.NotASeries,
	); err != nil {
		return nil, mapError(err)
	}
	return &booksv1.SetSeriesNotASeriesResponse{}, nil
}
