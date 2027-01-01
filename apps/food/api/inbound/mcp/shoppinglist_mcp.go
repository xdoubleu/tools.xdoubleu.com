package mcp

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	fmtamount "tools.xdoubleu.com/apps/food/api/inbound/amount"
	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/platform/api/mcptools"
)

type planIDArgs struct {
	PlanID string `json:"plan_id" jsonschema:"meal-plan id"`
}

type exportArgs struct {
	PlanID         string   `json:"plan_id"                   jsonschema:"meal-plan id"`
	ExcludedGroups []string `json:"excluded_groups,omitempty" jsonschema:"groups to skip"`
}

type shoppinglistTools struct {
	shopping *services.ShoppingService
	account  Account
}

// RegisterShoppingList exposes the app's read-only RPCs as MCP tools, scoped to the
// caller's family.
func RegisterShoppingList(
	add *mcptools.Tools, shopping *services.ShoppingService, account Account,
) {
	h := &shoppinglistTools{shopping: shopping, account: account}

	mcptools.AddReadTool(add, "food_get_custom_list",
		"The custom (manually added) shopping-list items.", h.getCustomList)
	mcptools.AddReadTool(
		add,
		"food_get_meal_plan_export_items",
		"Aggregated shopping items for a meal plan.",
		h.getMealPlanExportItems,
	)
	mcptools.AddReadTool(
		add,
		"food_get_plan_ingredient_groups",
		"The recipe/ingredient groups available to exclude for a plan.",
		h.getPlanIngredientGroups,
	)
	mcptools.AddReadTool(add, "food_list_item_names",
		"The known item names and merges.",
		h.listItemNames)
	mcptools.AddReadTool(add, "food_list_ingredient_units",
		"Units the family's recipes use per (merged) ingredient name.",
		h.listIngredientUnits)
}

func (h *shoppinglistTools) getCustomList(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.shopping.GetCustomList(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]ShoppingItem, len(items))
	for i, item := range items {
		out[i] = ShoppingItem{
			ID:         item.ID,
			Name:       item.Name,
			Amount:     fmtamount.Format(item.Amount),
			Unit:       item.Unit,
			RecipeName: item.RecipeName,
			GroupName:  item.GroupName,
		}
	}
	return &GetCustomListResponse{Items: out}, nil
}

func (h *shoppinglistTools) getMealPlanExportItems(
	ctx context.Context, args exportArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	planID, err := uuid.Parse(args.PlanID)
	if err != nil {
		return nil, errors.New("invalid plan ID")
	}
	today, end, pastSlots := services.ExportWindow(time.Now().UTC())
	items, err := h.shopping.GetMealPlanExportItems(
		ctx, planID, userID, today, end, pastSlots, args.ExcludedGroups,
	)
	if err != nil {
		return nil, err
	}
	out := make([]ShoppingItem, len(items))
	for i, item := range items {
		out[i] = ShoppingItem{
			Name:       item.Name,
			Amount:     fmtamount.Format(item.Amount),
			Unit:       item.Unit,
			ID:         item.ID,
			RecipeName: item.RecipeName,
			GroupName:  item.GroupName,
		}
	}
	return &GetMealPlanExportItemsResponse{Items: out}, nil
}

func (h *shoppinglistTools) getPlanIngredientGroups(
	ctx context.Context, args planIDArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	planID, err := uuid.Parse(args.PlanID)
	if err != nil {
		return nil, errors.New("invalid plan ID")
	}
	today, end, pastSlots := services.ExportWindow(time.Now().UTC())
	groups, err := h.shopping.GetPlanIngredientGroups(
		ctx, planID, userID, today, end, pastSlots,
	)
	if err != nil {
		return nil, err
	}
	out := make([]PlanIngredientGroup, len(groups))
	for i, g := range groups {
		out[i] = PlanIngredientGroup{
			RecipeName: g.RecipeName,
			GroupName:  g.GroupName,
		}
	}
	return &GetPlanIngredientGroupsResponse{Groups: out}, nil
}

func (h *shoppinglistTools) listItemNames(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	names, err := h.shopping.ListItemNames(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]ItemName, len(names))
	for i, n := range names {
		out[i] = ItemName{
			Name:       n.Name,
			CategoryID: "",
			Excluded:   n.Excluded,
			MergedInto: n.MergedInto,
		}
	}
	return &ListItemNamesResponse{Names: out}, nil
}

func (h *shoppinglistTools) listIngredientUnits(
	ctx context.Context, _ mcptools.NoArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	units, err := h.shopping.ListIngredientUnits(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]IngredientUnit, len(units))
	for i, u := range units {
		ids := u.RecipeIDs
		if ids == nil {
			ids = []string{}
		}
		out[i] = IngredientUnit{
			Name:      u.Name,
			Unit:      u.Unit,
			RecipeIDs: ids,
		}
	}
	return &ListIngredientUnitsResponse{Units: out}, nil
}
