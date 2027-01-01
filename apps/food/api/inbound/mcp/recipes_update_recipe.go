package mcp

import (
	"context"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/services"
)

// mcpUpdateRecipeDescription carries the edit conventions, so every MCP
// client gets them.
const mcpUpdateRecipeDescription = "Replace one recipe in the user's family " +
	"recipe book. Omitted draft preserves whether it is a draft; true/false " +
	"publishes or unpublishes it.\n" +
	"Read the recipe first with food_get_recipe, then send the complete " +
	"recipe back with your changes; UpdateRecipe is a full replacement, so " +
	"omitting an ingredient or step removes it.\n" +
	"Conventions:\n" +
	"- meal_type: \"light_meal\" or \"main_meal\"; effort: \"low\" or " +
	"\"high\"; empty/omitted leaves the field uncategorised.\n" +
	"- \"x or y\" ingredients: one entry per option sharing the same " +
	"alternative_group label; the first is the default.\n" +
	"- group_name only for sub-components (a sauce, a pesto)."

//nolint:lll // struct tags can't wrap
type mcpUpdateRecipeArgs struct {
	ID           string             `json:"id"              jsonschema:"recipe id"`
	Name         string             `json:"name"            jsonschema:"recipe name"`
	Steps        []string           `json:"steps"           jsonschema:"numbered steps"`
	BaseServings int32              `json:"base_servings"   jsonschema:"servings"`
	Ingredients  []mcpIngredientArg `json:"ingredients"     jsonschema:"in order"`
	MealType     string             `json:"meal_type"       jsonschema:"meal type"`
	Effort       string             `json:"effort"          jsonschema:"effort"`
	Draft        *bool              `json:"draft,omitempty" jsonschema:"publish/unpublish; omitted keeps current"`

	BatchServings *int32 `json:"batch_servings,omitempty" jsonschema:"batch size"`
}

// mcpUpdateRecipe replaces a recipe's content. When draft is omitted it
// preserves the current draft status; when passed it publishes or unpublishes.
func (h *recipesTools) mcpUpdateRecipe(
	ctx context.Context, args mcpUpdateRecipeArgs,
) (any, error) {
	userID, err := h.account.caller(ctx)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(args.ID)
	if err != nil {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "invalid recipe ID")
	}
	//nolint:exhaustruct // the draft flag is kept by the service
	in := services.RecipeInput{
		ID:            id,
		Name:          args.Name,
		Steps:         args.Steps,
		BaseServings:  int(args.BaseServings),
		BatchServings: batchServings(args.BatchServings),
		MealType:      args.MealType,
		Effort:        args.Effort,
		Ingredients:   ingredientInputs(args.Ingredients),
	}
	if args.Draft != nil {
		in.IsDraft = *args.Draft
		if err = h.recipes.Update(ctx, userID, in); err != nil {
			return nil, mapError(err)
		}
		updated, canEdit, servings, ingredients, getErr := h.recipes.GetScaled(
			ctx, id, userID, 0,
		)
		if getErr != nil {
			return nil, mapError(getErr)
		}
		return scaledRecipeResponse(userID, &services.ScaledRecipe{
			Recipe: updated, CanEdit: canEdit, Servings: servings,
			Ingredients: ingredients,
		}), nil
	}
	updated, err := h.recipes.UpdateKeepingDraft(ctx, userID, in)
	if err != nil {
		return nil, mapError(err)
	}
	return scaledRecipeResponse(userID, updated), nil
}
