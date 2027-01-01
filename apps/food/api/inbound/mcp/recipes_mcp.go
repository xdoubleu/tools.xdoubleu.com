package mcp

import (
	"context"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/platform/api/mcptools"
)

type mcpListRecipesArgs struct {
	MealType string `json:"meal_type,omitempty" jsonschema:"light_meal or main_meal"`
	Effort   string `json:"effort,omitempty"    jsonschema:"low or high"`
	Limit    int32  `json:"limit,omitempty"     jsonschema:"max recipes, default 50"`
	Offset   int32  `json:"offset,omitempty"    jsonschema:"pagination offset"`
}

type mcpRecipeArgs struct {
	ID       string `json:"id"                 jsonschema:"recipe id"`
	Servings int32  `json:"servings,omitempty" jsonschema:"scale ingredients to servings"`
}

type recipesTools struct {
	account Account
	recipes *services.RecipeService
	videos  *services.VideoService
}

// RegisterRecipes exposes the app's read RPCs, a video-text fetch and
// draft-preserving create/update write tools, scoped to the caller's family.
func RegisterRecipes(
	add *mcptools.Tools,
	recipes *services.RecipeService,
	videos *services.VideoService,
	account Account,
) {
	h := &recipesTools{
		account: account,
		recipes: recipes,
		videos:  videos,
	}

	mcptools.AddReadTool(add, "food_list_recipes",
		"Recipes in the user's family recipe book, sorted by name. "+
			"Summaries only: instructions and ingredients are omitted, use "+
			"food_get_recipe for those. "+
			"Page with limit/offset while has_more is true.", h.mcpListRecipes)
	mcptools.AddReadTool(add, "food_get_recipe",
		"A single recipe with its ingredients scaled to the requested servings.",
		h.mcpGetRecipe)
	mcptools.AddWriteTool(add, "food_create_recipe",
		mcpCreateRecipeDescription, h.mcpCreateRecipe)
	mcptools.AddWriteTool(add, "food_update_recipe",
		mcpUpdateRecipeDescription, h.mcpUpdateRecipe)
	mcptools.AddReadTool(add, "food_fetch_video",
		mcpFetchVideoDescription, h.mcpFetchVideo)
}

func (h *recipesTools) mcpListRecipes(
	ctx context.Context, args mcpListRecipesArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	list, hasMore, err := h.recipes.List(
		ctx,
		userID,
		args.MealType,
		args.Effort,
		args.Limit,
		args.Offset,
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &ListRecipesResponse{
		Recipes: recipesFrom(list),
		HasMore: hasMore,
	}, nil
}

func (h *recipesTools) mcpGetRecipe(
	ctx context.Context, args mcpRecipeArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(args.ID)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "invalid recipe ID")
	}
	recipe, canEdit, servings, ingredients, err := h.recipes.GetScaled(
		ctx, id, userID, int(args.Servings),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return scaledRecipeResponse(userID, &services.ScaledRecipe{
		Recipe: recipe, CanEdit: canEdit, Servings: servings, Ingredients: ingredients,
	}), nil
}
