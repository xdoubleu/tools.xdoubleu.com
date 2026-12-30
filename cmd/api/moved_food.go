package main

import (
	"context"
	"log/slog"
	"net/http"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/gate"
)

const foodURL = "https://food.xdoubleu.com"

// movedFood is what the home page and programs such as Claude still use of Food here,
// in Food's own database.
type movedFood struct {
	movedApp

	food    *food.Food
	account func(ctx context.Context, userID string) (string, error)
}

func newMovedFood(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) movedFood {
	app := food.New(
		ctx, authService, logger, cfg, ownDB(logger, cfg.FoodDBDsn, db),
		family.NewClient(cfg.FamilyAddress, cfg.FoodFamilyKey),
	)
	account := accountIn(db)
	return movedFood{
		movedApp: movedApp{
			App: app, MCPToolProvider: app.ToolsFor(account),
			migrate: cfg.FoodDBDsn == "",
		},
		food: app, account: account,
	}
}

// Routes leads calendar programs that are subscribed here to the new address. They
// don't come by the pages, which spa.Config.Moved covers.
func (movedFood) Routes(_ string, r *gate.Router) {
	r.Public("only leads to the new address").HandleFunc(
		"GET /mealplans/ical/",
		func(w http.ResponseWriter, r *http.Request) {
			//nolint:gosec // the host is ours and the path is this route's
			http.Redirect(w, r, foodURL+r.URL.EscapedPath(), http.StatusFound)
		},
	)
}
