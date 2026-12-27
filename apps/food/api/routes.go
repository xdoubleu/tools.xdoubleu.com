package food

import (
	connectv2 "connectrpc.com/connect/v2"

	mealplansical "tools.xdoubleu.com/apps/food/api/inbound/ical"
	foodmcp "tools.xdoubleu.com/apps/food/api/inbound/mcp"
	"tools.xdoubleu.com/apps/food/api/inbound/rpc"
	"tools.xdoubleu.com/gen/mealplans/v1/mealplansv1connect"
	"tools.xdoubleu.com/gen/recipes/v1/recipesv1connect"
	"tools.xdoubleu.com/gen/shoppinglist/v1/shoppinglistv1connect"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// Routes mounts every subject for the users of food.
func (a *Food) Routes(_ string, r *gate.Router) {
	// The path predates the food app: calendars are subscribed to it.
	r.Public("the link holds a secret").Handle(
		"GET /mealplans/ical/",
		mealplansical.NewHandler(a.services.Plans, a.Logger),
	)

	r.Users().Connect(func(s *connectv2.Server) {
		recipesv1connect.RegisterRecipesServiceHandler(
			s, rpc.NewRecipesHandler(a.services.Recipes),
		)
		mealplansv1connect.RegisterMealPlansServiceHandler(
			s, rpc.NewMealPlansHandler(a.services.Plans),
		)
		shoppinglistv1connect.RegisterShoppingListServiceHandler(
			s, rpc.NewShoppingListHandler(a.services.Shopping),
		)
	})
}

// RegisterMCPTools exposes the subjects' tools, scoped to the caller's family.
func (a *Food) RegisterMCPTools(t *mcptools.Tools) {
	foodmcp.RegisterRecipes(t.Users(), a.services.Recipes, a.services.Videos)
	foodmcp.RegisterMealPlans(t.Users(), a.services.Plans)
	foodmcp.RegisterShoppingList(t.Users(), a.services.Shopping)
}
