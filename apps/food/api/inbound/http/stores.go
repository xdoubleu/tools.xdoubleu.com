package http

import (
	"context"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
)

func storeFrom(s domain.Store) Named { return Named(s) }

func (h *Handler) listStores(
	ctx context.Context, _ *struct{},
) (*answers[Named], error) {
	stores, err := h.shopping.ListStores(ctx, visitor(ctx))
	return many(ctx, h, stores, err, storeFrom)
}

func (h *Handler) addStore(
	ctx context.Context, in *named,
) (*answer[Named], error) {
	store, err := h.shopping.CreateStore(
		ctx, visitor(ctx), noID(), in.Body.trimmed(),
	)
	return one(ctx, h, store, err, storeFrom)
}

func (h *Handler) renameStore(
	ctx context.Context, in *renamed,
) (*answer[Named], error) {
	store, err := h.shopping.RenameStore(
		ctx, visitor(ctx), in.id(), in.Body.trimmed(),
	)
	return one(ctx, h, store, err, storeFrom)
}

func (h *Handler) removeStore(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.shopping.DeleteStore(ctx, visitor(ctx), in.id()))
}

// listAisles lists the categories of a store, in the order someone walks past.
func (h *Handler) listAisles(
	ctx context.Context, in *Path,
) (*answers[Named], error) {
	categories, err := h.shopping.GetStoreCategories(ctx, visitor(ctx), in.id())
	return many(ctx, h, categories, err, categoryFrom)
}

type changedAisles struct {
	Path

	Body struct {
		// Each category once.
		IDs []string `json:"ids" maxItems:"200" uniqueItems:"true" nullable:"false"`
	}
}

func (h *Handler) setAisles(
	ctx context.Context, in *changedAisles,
) (*struct{}, error) {
	return h.done(ctx, h.shopping.SetStoreCategories(
		ctx, visitor(ctx), in.id(), listOf(in.Body.IDs, idOf),
	))
}
