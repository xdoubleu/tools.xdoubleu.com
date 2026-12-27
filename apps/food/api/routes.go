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
		return a.services.Auth.AppAccess(prefix, next)
	}

	// iCal feed: calendars can't sign in, so the link is the key, for as long as
	// the plan's owner can open food. Must precede ConnectRPC registration. The path
	// predates the food app: calendars are subscribed to it.
	mux.Handle(
		"GET /mealplans/ical/",
		mealplansical.NewHandler(a.services.Plans, a.services.Auth, prefix, a.Logger),
	)

	iapp.MountConnect(mux, a.Logger, access, func(s *connectv2.Server) {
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
func (a *Food) RegisterMCPTools(srv *mcp.Server) {
	foodmcp.RegisterRecipes(srv, a.services.Recipes, a.services.Videos)
	foodmcp.RegisterMealPlans(srv, a.services.Plans)
	foodmcp.RegisterShoppingList(srv, a.services.Shopping)
}
