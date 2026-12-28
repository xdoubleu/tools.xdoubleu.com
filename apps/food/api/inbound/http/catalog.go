package http

import (
	"context"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
)

// ItemName is a name that recipes, meals or the shopping list use.
type ItemName struct {
	Name string `json:"name"`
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

func (h *Handler) listNames(
	ctx context.Context, _ *struct{},
) (*answers[ItemName], error) {
	names, err := h.shopping.ListItemNames(ctx, visitor(ctx))
	return many(ctx, h, names, err, func(n domain.ItemName) ItemName {
		return ItemName{Name: n.Name, Excluded: n.Excluded, MergedInto: n.MergedInto}
	})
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
