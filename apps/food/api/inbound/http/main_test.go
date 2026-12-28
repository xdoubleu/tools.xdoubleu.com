package http_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	food "tools.xdoubleu.com/apps/food/api"
	foodhttp "tools.xdoubleu.com/apps/food/api/inbound/http"
	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/gate/gatetest"
)

const (
	ok       = http.StatusOK
	created  = http.StatusCreated
	gone     = http.StatusNoContent
	unknown  = http.StatusNotFound
	conflict = http.StatusConflict
	refused  = http.StatusUnprocessableEntity

	get  = http.MethodGet
	post = http.MethodPost
	put  = http.MethodPut
	del  = http.MethodDelete

	today    = "2029-12-28"
	tomorrow = "2029-12-29"
)

type body map[string]any

//nolint:gochecknoglobals //needed for tests
var testDB postgres.DB

func TestMain(m *testing.M) {
	_, testDB = foodtest.New()
	os.Exit(m.Run())
}

// clock is a morning before breakfast ends, already the next day in Brussels.
func clock() time.Time { return time.Date(2029, 12, 27, 23, 30, 0, 0, time.UTC) }

// client sends requests as one user.
type client struct {
	t    *testing.T
	user string
	url  string
}

func serve(t *testing.T, user string) client {
	t.Helper()
	ts := httptest.NewServer(gatetest.BuildMux(
		food.Standalone{Food: foodtest.NewFor(testDB, user), Now: clock},
	))
	t.Cleanup(ts.Close)
	return client{t: t, user: user, url: ts.URL + "/food"}
}

// family returns clients of two people of one family and of a stranger, none of
// whom have anything yet.
func family(t *testing.T) (client, client, client) {
	t.Helper()
	// The tests share a database, and what someone made stays theirs: new people.
	name := uuid.NewString()
	me, partner, stranger := name+"-me", name+"-partner", name+"-stranger"
	join(t, me, partner)
	join(t, stranger)
	return serve(t, me), serve(t, partner), serve(t, stranger)
}

// join puts users in a new family, out of the one they were in.
func join(t *testing.T, users ...string) {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, testDB.QueryRow(t.Context(),
		"INSERT INTO global.families DEFAULT VALUES RETURNING id").Scan(&id))
	for _, user := range users {
		_, err := testDB.Exec(t.Context(), `
			INSERT INTO global.family_members (user_id, family_id)
			VALUES ($1, $2)
			ON CONFLICT (user_id) DO UPDATE SET family_id = excluded.family_id`,
			user, id)
		require.NoError(t, err)
	}
}

// send returns the status and the raw answer.
func (c client) send(method, path string, in any) (int, string) {
	c.t.Helper()
	var sent io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		require.NoError(c.t, err)
		sent = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.url+path, sent)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	return res.StatusCode, string(raw)
}

func (c client) status(method, path string, in any) int {
	c.t.Helper()
	status, _ := c.send(method, path, in)
	return status
}

// want sends a request that has to succeed, and reads its answer.
func want[T any](c client, status int, method, path string, in any) T {
	c.t.Helper()
	got, raw := c.send(method, path, in)
	require.Equal(c.t, status, got, raw)
	var out T
	require.NoError(c.t, json.Unmarshal([]byte(raw), &out))
	return out
}

func read[T any](c client, path string) T {
	c.t.Helper()
	return want[T](c, ok, get, path, nil)
}

func (c client) add(path string, in any) string {
	c.t.Helper()
	return want[foodhttp.Made](c, created, post, path, in).ID
}

// plan is the address of the meal plan of the client's family.
func (c client) plan() string {
	c.t.Helper()
	plans := read[[]foodhttp.Named](c, "/plans")
	require.Len(c.t, plans, 1)
	return "/plans/" + plans[0].ID
}

func (c client) meals(plan string) []foodhttp.Meal {
	c.t.Helper()
	return read[[]foodhttp.Meal](c, plan+"/meals?from="+today+"&to="+tomorrow)
}

// pasta is a recipe for two people.
func pasta() body {
	return body{
		"name":         " Pasta ",
		"instructions": "Boil.\n\n Stir. ",
		"baseServings": 2,
		"draft":        false,
		"mealType":     "main_meal",
		"effort":       "low",
		"ingredients": []body{
			{"name": "Spaghetti", "amount": 200, "unit": "g"},
			{"name": "Tomato", "amount": 1.5, "unit": "", "group": "Sauce"},
			{"name": "Basil", "amount": 1, "unit": "", "alternative": "herb"},
			{"name": "Oregano", "amount": 1, "unit": "", "alternative": "herb"},
		},
	}
}

// with returns the body with one field changed.
func (b body) with(key string, value any) body {
	b[key] = value
	return b
}

func recipeMeal(day, slot, recipe string, servings int) body {
	return body{
		"day": day, "slot": slot, "recipeId": recipe, "servings": servings,
		"items": []body{}, "event": false,
	}
}

func itemMeal(day, slot string, event bool, items ...body) body {
	return body{
		"day": day, "slot": slot, "recipeId": "", "servings": 1,
		"items": items, "event": event,
	}
}

func (b body) without(keys ...string) body {
	for _, key := range keys {
		delete(b, key)
	}
	return b
}
