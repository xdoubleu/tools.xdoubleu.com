package http

import (
	"context"
	"slices"

	"tools.xdoubleu.com/apps/movies/api/internal/services"
)

type searchQuery struct {
	ListQuery

	Query string `query:"query" required:"true" maxLength:"200"`
}

func (h *Handler) search(
	ctx context.Context, in *searchQuery,
) (*answers[Found], error) {
	owner, err := h.owner(ctx, in.ListQuery)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	results, err := h.movies.Search(ctx, owner, in.Query)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answers[Found]{Body: listOf(results, foundFrom)}, nil
}

func (h *Handler) stats(ctx context.Context, in *ListQuery) (*answer[Stats], error) {
	owner, err := h.owner(ctx, *in)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	stats, err := h.movies.Stats(ctx, owner)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Stats]{Body: statsFrom(stats)}, nil
}

// services lists every streaming service there is, and which the visitor has.
func (h *Handler) services(
	ctx context.Context, _ *struct{},
) (*answers[Service], error) {
	mine, err := h.movies.Settings(ctx, visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	all, err := h.movies.AvailableProviders(ctx)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answers[Service]{Body: listOf(all,
		func(p services.CatalogRegionProvider) Service {
			return Service{
				ID: p.ID, Name: p.Name, LogoPath: p.LogoPath,
				Mine: slices.Contains(mine, p.ID),
			}
		},
	)}, nil
}

type servicePath struct {
	ID int64 `path:"id"`
}

func (h *Handler) addService(
	ctx context.Context, in *servicePath,
) (*struct{}, error) {
	return h.changeServices(ctx, func(mine []int64) []int64 {
		return append(mine, in.ID)
	})
}

func (h *Handler) removeService(
	ctx context.Context, in *servicePath,
) (*struct{}, error) {
	return h.changeServices(ctx, func(mine []int64) []int64 {
		return slices.DeleteFunc(mine, func(id int64) bool { return id == in.ID })
	})
}

func (h *Handler) changeServices(
	ctx context.Context, change func([]int64) []int64,
) (*struct{}, error) {
	mine, err := h.movies.Settings(ctx, visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	if _, err = h.movies.SetSettings(ctx, visitor(ctx), change(mine)); err != nil {
		return nil, h.failed(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}
