package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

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

// ListTodayMeals returns what userID eats today, for the home page. Someone without a
// Pocket ID account has nothing in Food.
func (f movedFood) ListTodayMeals(
	ctx context.Context, userID string, today time.Time,
) ([]food.TodayMeal, error) {
	account, err := f.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.food.ListTodayMeals(ctx, account, today)
}

// CountCustomListItems returns how many items are on userID's shopping list, for the
// home page.
func (f movedFood) CountCustomListItems(
	ctx context.Context, userID string,
) (int, error) {
	account, err := f.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return f.food.CountCustomListItems(ctx, account)
}
