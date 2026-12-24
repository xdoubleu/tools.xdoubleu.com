package mcp

import (
	"context"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"

	"tools.xdoubleu.com/apps/food/api/inbound/protomap"
	"tools.xdoubleu.com/apps/food/api/internal/recipes/services"
	recipesv1 "tools.xdoubleu.com/gen/recipes/v1"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

const recipesAppName = "recipes"

type mcpListRecipesArgs struct {
	Limit  int32 `json:"limit,omitempty"  jsonschema:"max recipes, default 50"`
	Offset int32 `json:"offset,omitempty" jsonschema:"pagination offset"`
}

type mcpRecipeArgs struct {
	ID       string `json:"id"                 jsonschema:"recipe id"`
	Servings int32  `json:"servings,omitempty" jsonschema:"scale ingredients to servings"`
}

type recipesTools struct {
	recipes *services.RecipeService
	videos  *services.VideoService
}

// RegisterRecipes exposes the app's read RPCs, a video-text fetch and
// draft-preserving create/update write tools, scoped to the caller's family.
func RegisterRecipes(
	srv *mcp.Server,
	recipes *services.RecipeService,
	videos *services.VideoService,
) {
	h := &recipesTools{
		recipes: recipes,
		videos:  videos,
	}

	mcptools.AddReadTool(srv, recipesAppName, "recipes_list_recipes",
		"Recipes in the user's family recipe book, sorted by name. "+
			"Summaries only: instructions and ingredients are omitted, use "+
			"recipes_get_recipe for those. "+
			"Page with limit/offset while has_more is true.", h.mcpListRecipes)
	mcptools.AddReadTool(srv, recipesAppName, "recipes_get_recipe",
		"A single recipe with its ingredients scaled to the requested servings.",
		h.mcpGetRecipe)
	mcptools.AddWriteTool(srv, recipesAppName, "recipes_create_recipe",
		mcpCreateRecipeDescription, h.mcpCreateRecipe)
	mcptools.AddWriteTool(srv, recipesAppName, "recipes_update_recipe",
		mcpUpdateRecipeDescription, h.mcpUpdateRecipe)
	mcptools.AddReadTool(srv, recipesAppName, "recipes_fetch_video",
		mcpFetchVideoDescription, h.mcpFetchVideo)
}

func (h *recipesTools) mcpListRecipes(
	ctx context.Context, args mcpListRecipesArgs,
) (proto.Message, error) {
	userID, err := recipesCallerID(ctx)
	if err != nil {
		return nil, err
	}
	list, hasMore, err := h.recipes.List(
		ctx,
		userID,
		"",
		"",
		args.Limit,
		args.Offset,
	)
	if err != nil {
		return nil, protomap.MapError(err)
	}
	return &recipesv1.ListRecipesResponse{
		Recipes: protomap.Recipes(list),
		HasMore: hasMore,
	}, nil
}

func (h *recipesTools) mcpGetRecipe(
	ctx context.Context, args mcpRecipeArgs,
) (proto.Message, error) {
	userID, err := recipesCallerID(ctx)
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
		return nil, protomap.MapError(err)
	}
	return protomap.ScaledRecipeResponse(userID, &services.ScaledRecipe{
		Recipe: recipe, CanEdit: canEdit, Servings: servings, Ingredients: ingredients,
	}), nil
}

// recipesCallerID returns the authenticated caller's user ID.
func recipesCallerID(ctx context.Context) (string, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", connect.Errorf(connect.CodeUnauthenticated, "user not authenticated")
	}
	return user.ID, nil
}
