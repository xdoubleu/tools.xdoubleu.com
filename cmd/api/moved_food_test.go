package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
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

func TestMovedFoodReadsTheOwnDatabase(t *testing.T) {
	userID, subject := linkedPerson(t)
	unlinked := subjectOf(t, freshTestUser(t))
	moved, own := movedFoodOn(t, familyApp{})
	today := time.Date(2026, time.March, 2, 0, 0, 0, 0, time.UTC)
	exec1(t, own, `
		WITH plan AS (
			INSERT INTO mealplans.plans (owner_user_id, name)
			VALUES ('`+subject+`', 'Ours') RETURNING id
		)
		INSERT INTO mealplans.plan_meals
			(plan_id, meal_date, meal_slot, custom_name, servings)
		SELECT id, '2026-03-02', 'evening', 'Soup', 2 FROM plan`)

	meals, err := moved.ListTodayMeals(t.Context(), userID, today)
	require.NoError(t, err)
	assert.Equal(t,
		[]food.TodayMeal{{Date: "2026-03-02", Slot: "evening", Name: "Soup"}}, meals)
	meals, err = moved.ListTodayMeals(t.Context(), unlinked, today)
	require.NoError(t, err)
	assert.Empty(t, meals)

	for _, person := range []string{userID, unlinked} {
		count, countErr := moved.CountCustomListItems(t.Context(), person)
		require.NoError(t, countErr)
		assert.Zero(t, count)
	}
}

func TestMovedFoodFailsWithoutAnAnswer(t *testing.T) {
	userID, subject := linkedPerson(t)
	moved, _ := movedFoodOn(t, familyApp{subject: uuid.Nil})
	_, err := moved.CountCustomListItems(t.Context(), userID)
	require.Error(t, err)

	broken, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = moved.CountCustomListItems(broken, userID)
	require.Error(t, err)
	_, err = moved.ListTodayMeals(broken, userID, time.Time{})
	require.Error(t, err)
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
