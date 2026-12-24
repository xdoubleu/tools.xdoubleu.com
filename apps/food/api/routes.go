package food

import (
	"fmt"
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

func (a *Recipes) Routes(prefix string, mux *http.ServeMux) {
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			recipesv1connect.RegisterRecipesServiceHandler(
				s,
				rpc.NewRecipesHandler(a.services.Recipes),
			)
		},
	)
}

// RegisterMCPTools exposes the app's read RPCs, a video-text fetch and
// draft-preserving create/update write tools, scoped to the caller's family.
func (a *Recipes) RegisterMCPTools(srv *mcp.Server) {
	foodmcp.RegisterRecipes(srv, a.services.Recipes, a.services.Videos)
}

func (a *MealPlans) Routes(prefix string, mux *http.ServeMux) {
	p := fmt.Sprintf("/%s", prefix)

	// iCal feed (public, no auth) — must precede ConnectRPC registration.
	mux.Handle(
		fmt.Sprintf("GET %s/ical/", p),
		mealplansical.NewHandler(a.services.Plans, a.Logger),
	)

	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			mealplansv1connect.RegisterMealPlansServiceHandler(
				s,
				rpc.NewMealPlansHandler(a.services.Plans),
			)
		},
	)
}

// RegisterMCPTools exposes the app's read-only RPCs as MCP tools.
func (a *MealPlans) RegisterMCPTools(srv *mcp.Server) {
	foodmcp.RegisterMealPlans(srv, a.services.Plans)
}

func (a *ShoppingList) Routes(prefix string, mux *http.ServeMux) {
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			shoppinglistv1connect.RegisterShoppingListServiceHandler(
				s,
				rpc.NewShoppingListHandler(a.services.Shopping),
			)
		},
	)
}

// RegisterMCPTools exposes the app's read-only RPCs as MCP tools.
func (a *ShoppingList) RegisterMCPTools(srv *mcp.Server) {
	foodmcp.RegisterShoppingList(srv, a.services.Shopping)
}
