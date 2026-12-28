package http

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
)

// ItemName is a name that recipes, meals or the shopping list use.
type ItemName struct {
	Name string `json:"name"`
	// Empty when it has none.
	CategoryID string `json:"categoryId"`
	// Only in meals whose items stay off the shopping list.
	Excluded bool `json:"excluded"`
	// The name it is bought as; empty when that is its own.
	MergedInto string `json:"mergedInto"`
}

// IngredientUnit is a unit that recipes use for an ingredient.
type IngredientUnit struct {
	Name      string   `json:"name"`
	Unit      string   `json:"unit"`
	RecipeIDs []string `json:"recipeIds" nullable:"false"`
}

func categoryFrom(c domain.Category) Named { return Named(c) }

func (h *Handler) listCategories(
	ctx context.Context, _ *struct{},
) (*answers[Named], error) {
	categories, err := h.shopping.ListCategories(ctx, visitor(ctx))
	return many(ctx, h, categories, err, categoryFrom)
}

type named struct{ Body Name }

func (h *Handler) addCategory(
	ctx context.Context, in *named,
) (*answer[Named], error) {
	category, err := h.shopping.CreateCategory(
		ctx, visitor(ctx), noID(), in.Body.trimmed(),
	)
	return one(ctx, h, category, err, categoryFrom)
}

func (h *Handler) renameCategory(
	ctx context.Context, in *renamed,
) (*answer[Named], error) {
	category, err := h.shopping.RenameCategory(
		ctx, visitor(ctx), in.id(), in.Body.trimmed(),
	)
	return one(ctx, h, category, err, categoryFrom)
}

func (h *Handler) removeCategory(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.shopping.DeleteCategory(ctx, visitor(ctx), in.id()))
}

func (h *Handler) listNames(
	ctx context.Context, _ *struct{},
) (*answers[ItemName], error) {
	names, err := h.shopping.ListItemNames(ctx, visitor(ctx))
	return many(ctx, h, names, err, func(n domain.ItemName) ItemName {
		return ItemName(n)
	})
}

type nameCategory struct {
	Body struct {
		Name

		// Empty takes the category away.
		CategoryID string `json:"categoryId"`
	}
}

func (h *Handler) setNameCategory(
	ctx context.Context, in *nameCategory,
) (*struct{}, error) {
	category := idOf(in.Body.CategoryID)
	// Without this, a mistake in the ID would take the category away.
	if category == uuid.Nil && in.Body.CategoryID != "" {
		return nil, h.failed(ctx, database.ErrResourceNotFound)
	}
	return h.done(ctx, h.shopping.SetItemCategory(
		ctx, visitor(ctx), in.Body.trimmed(), category,
	))
}

type nameExcluded struct {
	Body struct {
		Name

		Excluded bool `json:"excluded"`
	}
}

// setNameExcluded keeps a name off the shopping list, or puts it back.
func (h *Handler) setNameExcluded(
	ctx context.Context, in *nameExcluded,
) (*struct{}, error) {
	return h.done(ctx, h.shopping.SetItemExcluded(
		ctx, visitor(ctx), in.Body.trimmed(), in.Body.Excluded,
	))
}

type nameMerged struct {
	Body struct {
		Name

		// The name to buy it as; empty for its own again.
		Into string `json:"into" maxLength:"200"`
	}
}

func (h *Handler) mergeName(ctx context.Context, in *nameMerged) (*struct{}, error) {
	return h.done(ctx, h.shopping.SetItemAlias(
		ctx, visitor(ctx), in.Body.trimmed(), in.Body.Into,
	))
}

func (h *Handler) listUnits(
	ctx context.Context, _ *struct{},
) (*answers[IngredientUnit], error) {
	units, err := h.shopping.ListIngredientUnits(ctx, visitor(ctx))
	return many(ctx, h, units, err, func(u domain.IngredientUnit) IngredientUnit {
		return IngredientUnit(u)
	})
}
