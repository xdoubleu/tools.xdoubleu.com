package food

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	mealplansical "tools.xdoubleu.com/apps/food/api/inbound/ical"
	foodmcp "tools.xdoubleu.com/apps/food/api/inbound/mcp"
	"tools.xdoubleu.com/apps/food/api/inbound/rpc"
	"tools.xdoubleu.com/gen/mealplans/v1/mealplansv1connect"
	"tools.xdoubleu.com/gen/recipes/v1/recipesv1connect"
	"tools.xdoubleu.com/gen/shoppinglist/v1/shoppinglistv1connect"
	iapp "tools.xdoubleu.com/platform/api/app"
)

// Routes mounts every subject behind the food grant.
func (a *Food) Routes(prefix string, mux *http.ServeMux) {
	access := func(next http.HandlerFunc) http.HandlerFunc {
		return a.MealPlans.services.Auth.AppAccess(prefix, next)
	}

	// iCal feed (public, no auth) — must precede ConnectRPC registration. The
	// path predates the food app: calendars are subscribed to it.
	mux.Handle(
		"GET /mealplans/ical/",
		mealplansical.NewHandler(a.MealPlans.services.Plans, a.Logger),
	)

	iapp.MountConnect(mux, a.Logger, access, func(s *connectv2.Server) {
		recipesv1connect.RegisterRecipesServiceHandler(
			s, rpc.NewRecipesHandler(a.Recipes.services.Recipes),
		)
		mealplansv1connect.RegisterMealPlansServiceHandler(
			s, rpc.NewMealPlansHandler(a.MealPlans.services.Plans),
		)
		shoppinglistv1connect.RegisterShoppingListServiceHandler(
			s, rpc.NewShoppingListHandler(a.ShoppingList.services.Shopping),
		)
	})
}

// RegisterMCPTools exposes the subjects' tools, scoped to the caller's family.
func (a *Food) RegisterMCPTools(srv *mcp.Server) {
	foodmcp.RegisterRecipes(srv, a.Recipes.services.Recipes, a.Recipes.services.Videos)
	foodmcp.RegisterMealPlans(srv, a.MealPlans.services.Plans)
	foodmcp.RegisterShoppingList(srv, a.ShoppingList.services.Shopping)
}
