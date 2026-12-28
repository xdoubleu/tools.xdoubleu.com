package http

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/services"
)

// ShoppingItem is something someone put on the shopping list.
type ShoppingItem struct {
	Item

	ID string `json:"id"`
}

// PlannedItem is something a planned meal needs.
type PlannedItem struct {
	Item

	// The recipe and the part of it that need this; empty for other meals.
	RecipeName string `json:"recipeName"`
	Group      string `json:"group"`
}

// Group is a part of a recipe, such as "Sauce".
type Group struct {
	RecipeName string `json:"recipeName"`
	Name       string `json:"name"`
}

func shoppingItemFrom(i domain.ShoppingItem) ShoppingItem {
	return ShoppingItem{
		Item: Item{Name: i.Name, Amount: rounded(i.Amount), Unit: i.Unit},
		ID:   i.ID,
	}
}

func (h *Handler) listShopping(
	ctx context.Context, _ *struct{},
) (*answers[ShoppingItem], error) {
	items, err := h.shopping.GetCustomList(ctx, visitor(ctx))
	return many(ctx, h, items, err, shoppingItemFrom)
}

type newShoppingItem struct{ Body Item }

func (h *Handler) addShopping(
	ctx context.Context, in *newShoppingItem,
) (*answer[ShoppingItem], error) {
	item, err := h.shopping.AddItem(
		ctx, visitor(ctx), noID(), strings.TrimSpace(in.Body.Name),
		strings.TrimSpace(in.Body.Unit), in.Body.Amount,
	)
	return one(ctx, h, item, err, shoppingItemFrom)
}

// noID lets the database pick the ID of something new.
func noID() uuid.NullUUID { return uuid.NullUUID{UUID: uuid.Nil, Valid: false} }

type changedShoppingItem struct {
	Path

	Body Item
}

func (h *Handler) changeShopping(
	ctx context.Context, in *changedShoppingItem,
) (*answer[ShoppingItem], error) {
	item, err := h.shopping.UpdateItem(
		ctx, visitor(ctx), in.id(), strings.TrimSpace(in.Body.Name),
		strings.TrimSpace(in.Body.Unit), in.Body.Amount,
	)
	return one(ctx, h, item, err, shoppingItemFrom)
}

func (h *Handler) removeShopping(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.shopping.DeleteItem(ctx, visitor(ctx), in.id()))
}

type ingredientsQuery struct {
	Path

	// Groups to leave out.
	Without []string `query:"without,explode" maxItems:"100"`
}

// listIngredients adds up what the meals of the next two weeks need.
func (h *Handler) listIngredients(
	ctx context.Context, in *ingredientsQuery,
) (*answers[PlannedItem], error) {
	start, end, past := services.ExportWindow(h.now())
	items, err := h.shopping.GetMealPlanExportItems(
		ctx, in.id(), visitor(ctx), start, end, past, in.Without,
	)
	return many(ctx, h, items, err, func(i domain.ShoppingItem) PlannedItem {
		return PlannedItem{
			Item:       Item{Name: i.Name, Amount: rounded(i.Amount), Unit: i.Unit},
			RecipeName: i.RecipeName,
			Group:      i.GroupName,
		}
	})
}

// listGroups lists the parts of the recipes of the next two weeks.
func (h *Handler) listGroups(
	ctx context.Context, in *Path,
) (*answers[Group], error) {
	start, end, past := services.ExportWindow(h.now())
	groups, err := h.shopping.GetPlanIngredientGroups(
		ctx, in.id(), visitor(ctx), start, end, past,
	)
	return many(ctx, h, groups, err, func(g domain.PlanIngredientGroup) Group {
		return Group{RecipeName: g.RecipeName, Name: g.GroupName}
	})
}
