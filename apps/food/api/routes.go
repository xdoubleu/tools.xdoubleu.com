package food

import (
	"context"
	"net/http"
	"time"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	foodhttp "tools.xdoubleu.com/apps/food/api/inbound/http"
	mealplansical "tools.xdoubleu.com/apps/food/api/inbound/ical"
	foodmcp "tools.xdoubleu.com/apps/food/api/inbound/mcp"
	"tools.xdoubleu.com/apps/food/api/inbound/rpc"
	"tools.xdoubleu.com/gen/mealplans/v1/mealplansv1connect"
	"tools.xdoubleu.com/gen/recipes/v1/recipesv1connect"
	"tools.xdoubleu.com/gen/shoppinglist/v1/shoppinglistv1connect"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
)

// Routes mounts every subject for the users of food.
func (a *Food) Routes(_ string, r *gate.Router) {
	a.calendar(r)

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

// calendar serves a plan to calendar programs. The gateway checked the
// person's calendar key and says who they are; the plan must be theirs to see.
func (a *Food) calendar(r *gate.Router) {
	// The path predates the food app: calendars are subscribed to it.
	r.Users().Handle(
		"GET /mealplans/ical/",
		mealplansical.NewHandler(a.services.Plans, a.Logger),
	)
}

// Standalone is Food in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct {
	*Food

	// Now is the clock that says which planned meals are still to shop for.
	Now func() time.Time
}

// ApplyMigrations first makes the family tables that old migrations and the
// family lookups read.
func (s Standalone) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	if err := family.CreateTables(ctx, db); err != nil {
		return err
	}
	return s.Food.ApplyMigrations(ctx, db)
}

// Routes adds the plain HTTP API, for the users of food, and the calendars.
func (s Standalone) Routes(_ string, r *gate.Router) {
	s.api(r)
	s.calendar(r)
}

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	return s.api(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Food")
	foodhttp.New(s.services, s.Logger, s.Now).Owned(api.On(r.Users()))
	return api
}

// Tools are the app's tools for programs, on a server where people have other IDs
// than in Food.
type Tools struct {
	food    *Food
	account foodmcp.Account
}

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *Food) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// ToolsFor returns the tools; account says who a user of the server is in Food.
func (a *Food) ToolsFor(account foodmcp.Account) Tools {
	return Tools{food: a, account: account}
}

// RegisterMCPTools adds the tools of every subject to t.
func (s Tools) RegisterMCPTools(t *mcptools.Tools) {
	all := s.food.services
	foodmcp.RegisterRecipes(t.Users(), all.Recipes, all.Videos, s.account)
	foodmcp.RegisterMealPlans(t.Users(), all.Plans, s.account)
	foodmcp.RegisterShoppingList(t.Users(), all.Shopping, s.account)
}
