package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
)

// movedFoodOn is what the old server has of Food, with Food's own database and the
// Family app.
func movedFoodOn(t *testing.T, app familyApp) (movedFood, *pgxpool.Pool) {
	t.Helper()
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	cfg, logger := testApp.config, logging.NewNopLogger()
	cfg.FoodDBDsn = serviceDBURL(t, "", name)
	cfg.FamilyAddress, cfg.FoodFamilyKey = server.URL, "the key"
	//nolint:exhaustruct // only the app is migrated
	require.NoError(t, food.Standalone{
		Food: food.New(t.Context(), nil, logger, cfg, own, nil),
	}.ApplyMigrations(t.Context(), own))
	moved := newMovedFood(t.Context(), testApp.auth, logger, cfg, testApp.db)
	t.Cleanup(func() { _ = moved.Shutdown(t.Context()) })
	return moved, own
}

// Calendar programs keep the address they once got.
func TestMovedFoodLeadsCalendarsToTheNewAddress(t *testing.T) {
	moved, _ := movedFoodOn(t, familyApp{})
	mux := http.NewServeMux()
	moved.Routes("food", gate.New(mux, logging.NewNopLogger(), nil, access.Of("food")))
	for asked, leads := range map[string]string{
		"/mealplans/ical/a.ics":      foodURL + "/mealplans/ical/a.ics",
		"/mealplans/ical/%2F%2Fevil": foodURL + "/mealplans/ical/%2F%2Fevil",
	} {
		answer := httptest.NewRecorder()
		mux.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, asked, nil))
		assert.Equal(t, http.StatusFound, answer.Code)
		assert.Equal(t, leads, answer.Header().Get("Location"))
	}
}
