package http_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	foodhttp "tools.xdoubleu.com/apps/food/api/inbound/http"
)

func TestMeals(t *testing.T) {
	me, other, _ := family(t)
	plan := me.plan()
	assert.Equal(t, plan, other.plan())
	recipe := me.add("/recipes", pasta())

	assert.Equal(t, gone, me.status(post, plan+"/meals",
		recipeMeal(today, "evening", recipe, 3)))
	assert.Equal(t, gone, other.status(post, plan+"/meals",
		itemMeal(tomorrow, "noon", false,
			body{"name": "Bread\nrolls", "amount": 2.5, "unit": "big\tbags"},
			body{"name": "Cheese", "amount": 0, "unit": "g"},
		)))

	meals := me.meals(plan)
	require.Len(t, meals, 2)
	assert.Equal(t, "Pasta", meals[0].RecipeName)
	assert.Equal(t, 3, meals[0].Servings)
	assert.Empty(t, meals[0].Items)
	assert.Equal(t, today, time.Time(meals[0].Day).Format(time.DateOnly))
	assert.Equal(t, "evening", meals[0].Slot)
	assert.Empty(t, meals[1].RecipeID)
	// A line end or a tab doesn't make two items of one.
	assert.Equal(t, []foodhttp.Item{
		{Name: "Bread rolls", Amount: 2.5, Unit: "big bags"},
		{Name: "Cheese", Amount: 0, Unit: ""},
	}, meals[1].Items)

	path := plan + "/meals/" + meals[0].ID
	assert.Equal(t, gone, other.status(put, path,
		itemMeal("", "", true, body{"name": "Party", "amount": 0, "unit": ""}).
			without("day", "slot")))
	assert.Equal(t, gone, me.status(put, path+"/moment",
		body{"day": tomorrow, "slot": "breakfast"}))
	meals = me.meals(plan)
	require.Len(t, meals, 2)
	assert.Equal(t, "breakfast", meals[0].Slot)
	assert.True(t, meals[0].Event)
	assert.Empty(t, meals[0].RecipeID)

	assert.Equal(t, gone, me.status(del, path, nil))
	assert.Len(t, me.meals(plan), 1)
}

func TestMealsAreChecked(t *testing.T) {
	me, _, stranger := family(t)
	meals := me.plan() + "/meals"
	theirs := stranger.add("/recipes", pasta())

	assert.Equal(t, refused, me.status(post, meals, itemMeal(today, "noon", false)))
	assert.Equal(t, refused, me.status(post, meals,
		recipeMeal(today, "midnight", theirs, 1)))
	assert.Equal(t, refused, me.status(post, meals,
		recipeMeal("someday", "noon", theirs, 1)))
	// A recipe of another family is as unknown as one that doesn't exist.
	for _, recipe := range []string{theirs, "none"} {
		assert.Equal(t, unknown, me.status(post, meals,
			recipeMeal(today, "noon", recipe, 1)))
	}
}

func TestAnOldMealWithAStrangeAmount(t *testing.T) {
	me, _, _ := family(t)
	plan := me.plan()
	_, err := testDB.Exec(t.Context(), `
		INSERT INTO mealplans.plan_meals (plan_id, meal_date, meal_slot, custom_name)
		VALUES ($1, $2, 'noon', E'Rice\tsome\n\nBeans')`,
		plan[len("/plans/"):], clock().Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, []foodhttp.Item{
		{Name: "Rice", Amount: 0, Unit: ""}, {Name: "Beans", Amount: 0, Unit: ""},
	}, me.meals(plan)[0].Items)
}

func TestRenamingAPlanLeavesItsCalendarAlone(t *testing.T) {
	me, other, _ := family(t)
	plan := me.plan()
	id := plan[len("/plans/"):]
	_, err := testDB.Exec(t.Context(), `
		UPDATE mealplans.plans
		SET ical_hide_past = TRUE, ical_hide_slots = '{noon}' WHERE id = $1`, id)
	require.NoError(t, err)

	assert.Equal(t, gone, other.status(put, plan+"/name", body{"name": " Ours "}))
	assert.Equal(t, "Ours", read[[]foodhttp.Named](me, "/plans")[0].Name)
	assert.Equal(t, refused, me.status(put, plan+"/name", body{"name": " "}))

	var past bool
	var slots []string
	require.NoError(t, testDB.QueryRow(t.Context(), `
		SELECT ical_hide_past, ical_hide_slots FROM mealplans.plans WHERE id = $1`,
		id).Scan(&past, &slots))
	assert.True(t, past)
	assert.Equal(t, []string{"noon"}, slots)
}

func TestSuggestions(t *testing.T) {
	me, _, _ := family(t)
	recipe := me.add("/recipes", pasta())
	me.add("/recipes", pasta().with("draft", true))
	assert.Equal(t,
		[]foodhttp.Suggestion{{RecipeID: recipe, Servings: 2, Fresh: true}},
		read[[]foodhttp.Suggestion](
			me, me.plan()+"/suggestions?slot=noon&day="+today,
		))
}

func TestCalendar(t *testing.T) {
	me, other, stranger := family(t)
	plan := me.plan()
	first := read[foodhttp.CalendarSettings](me, plan+"/calendar")
	assert.Empty(t, first.HideSlots)
	assert.False(t, first.HidePast)

	name := read[[]foodhttp.Named](me, "/plans")[0].Name
	assert.Equal(t, gone, other.status(put, plan+"/calendar",
		body{"hideSlots": []string{"breakfast", "noon"}, "hidePast": true}))
	saved := read[foodhttp.CalendarSettings](me, plan+"/calendar")
	assert.Equal(t, []string{"breakfast", "noon"}, saved.HideSlots)
	assert.True(t, saved.HidePast)
	assert.Equal(t, name, read[[]foodhttp.Named](me, "/plans")[0].Name)

	assert.Equal(t, refused, me.status(put, plan+"/calendar",
		body{"hideSlots": []string{"midnight"}, "hidePast": false}))

	// What a stranger is refused changes nothing.
	assert.Equal(t, unknown, stranger.status(post, plan+"/calendar/key", nil))
	assert.Equal(t, saved, read[foodhttp.CalendarSettings](me, plan+"/calendar"))
}

func TestCalendarKey(t *testing.T) {
	me, other, stranger := family(t)
	plan := me.plan()
	id := strings.TrimPrefix(plan, "/plans/")

	pocketID := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/oidc/token", r.URL.Path)
			require.NoError(t, r.ParseForm())
			assert.Equal(t, "authorization_code", r.Form.Get("grant_type"))
			assert.Equal(t, "calendar", r.Form.Get("client_id"))
			assert.Equal(t, "good", r.Form.Get("code"))
			assert.NotEmpty(t, r.Form.Get("code_verifier"))
			assert.Equal(t, "https://food.xdoubleu.com/calendar/callback",
				r.Form.Get("redirect_uri"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(
				[]byte(`{"access_token":"key-123","token_type":"Bearer","expires_in":31536000}`),
			)
		}))
	defer pocketID.Close()
	t.Setenv("POCKET_ID_URL", "https://id.example")
	t.Setenv("POCKET_ID_ADDRESS", pocketID.URL)
	owner := serve(t, me.user)

	made := want[foodhttp.CalendarKey](owner, ok, post, plan+"/calendar/key", nil)
	at, err := url.Parse(made.URL)
	require.NoError(t, err)
	assert.Equal(t, "id.example", at.Host)
	assert.Equal(t, "/authorize", at.Path)
	query := at.Query()
	assert.Equal(t, "calendar", query.Get("client_id"))
	assert.Equal(t, "https://food.xdoubleu.com/calendar/callback",
		query.Get("redirect_uri"))
	assert.Equal(t, "openid groups", query.Get("scope"))
	assert.Equal(t, "S256", query.Get("code_challenge_method"))
	assert.NotEmpty(t, query.Get("code_challenge"))
	state := query.Get("state")
	require.NotEmpty(t, state)

	// Someone else in the family can't finish the owner's calendar key.
	assert.Equal(t, refused, other.status(post, "/calendar/key",
		body{"state": state, "code": "good"}))
	// A stranger can't start one for the plan either.
	assert.Equal(t, unknown, stranger.status(post, plan+"/calendar/key", nil))

	link := want[foodhttp.CalendarLink](owner, ok, post, "/calendar/key",
		body{"state": state, "code": "good"})
	assert.Equal(t, "key-123", link.Token)
	assert.Equal(t, id, link.Plan)
	// The answer works once.
	assert.Equal(t, refused, owner.status(post, "/calendar/key",
		body{"state": state, "code": "good"}))
	assert.Equal(t, refused, owner.status(post, "/calendar/key",
		body{"state": "unknown", "code": "good"}))
}

func TestCalendarFeed(t *testing.T) {
	me, other, stranger := family(t)
	plan := me.plan()
	id := strings.TrimPrefix(plan, "/plans/")
	recipe := me.add("/recipes", pasta())
	require.Equal(t, gone, me.status(post, plan+"/meals",
		recipeMeal(today, "noon", recipe, 2)))

	feed := func(c client, file string) (int, string, string) {
		base := strings.TrimSuffix(c.url, "/food")
		res, err := http.Get(base + "/mealplans/ical/" + file)
		require.NoError(t, err)
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res.StatusCode, res.Header.Get("Content-Type"), string(raw)
	}

	status, kind, body := feed(me, id+".ics")
	assert.Equal(t, ok, status)
	assert.Contains(t, kind, "text/calendar")
	assert.Contains(t, body, "Pasta")
	// Their family sees the same plan.
	status, _, _ = feed(other, id+".ics")
	assert.Equal(t, ok, status)
	// A stranger and a bad address find nothing.
	status, _, _ = feed(stranger, id+".ics")
	assert.Equal(t, unknown, status)
	status, _, _ = feed(me, "not-a-uuid.ics")
	assert.Equal(t, unknown, status)
	status, _, _ = feed(me, uuid.NewString()+".ics")
	assert.Equal(t, unknown, status)
}

// TestAPlanOfAnotherFamily tries everything on someone else's plan.
func TestAPlanOfAnotherFamily(t *testing.T) {
	me, _, stranger := family(t)
	plan := me.plan()
	recipe := me.add("/recipes", pasta())
	require.Equal(t, gone, me.status(post, plan+"/meals",
		recipeMeal(today, "noon", recipe, 1)))
	meal := "/meals/" + me.meals(plan)[0].ID
	theirs := stranger.add("/recipes", pasta())
	content := recipeMeal("", "", theirs, 1).without("day", "slot")
	moment := body{"day": tomorrow, "slot": "noon"}

	for _, one := range []struct {
		method, path string
		in           any
	}{
		{get, "/meals?from=" + today + "&to=" + today, nil},
		{post, "/meals", recipeMeal(today, "noon", theirs, 1)},
		{put, meal, content},
		{put, meal + "/moment", moment},
		{del, meal, nil},
		{put, "/name", body{"name": "Mine now"}},
		{get, "/suggestions?slot=noon&day=" + today, nil},
		{get, "/ingredients", nil},
		{get, "/ingredient-groups", nil},
		{get, "/calendar", nil},
		{put, "/calendar", body{"hideSlots": []string{}, "hidePast": true}},
		{post, "/calendar/key", nil},
	} {
		for _, plan := range []string{plan, "/plans/none"} {
			assert.Equal(t, unknown, stranger.status(one.method, plan+one.path, one.in),
				one.method+" "+one.path)
		}
	}
	// Nor through their own plan.
	own := stranger.plan()
	assert.Equal(t, gone, stranger.status(del, own+meal, nil))
	assert.Equal(t, gone, stranger.status(put, own+meal+"/moment", moment))
	assert.Equal(t, gone, stranger.status(put, own+meal, content))

	meals := me.meals(plan)
	require.Len(t, meals, 1)
	assert.Equal(t, recipe, meals[0].RecipeID)
	assert.Equal(t, today, time.Time(meals[0].Day).Format(time.DateOnly))
	// A planned recipe can't go.
	assert.Equal(t, conflict, me.status(del, "/recipes/"+recipe, nil))
}

// The pages open the first plan, so one that nobody uses must not hide the one that
// the family does use.
func TestThePlanInUseComesFirst(t *testing.T) {
	me, partner, _ := family(t)
	first := func(c client) string {
		return read[[]foodhttp.Named](c, "/plans")[0].ID
	}
	plans := map[string]string{}
	for name, owner := range map[string]string{
		"A never used": me.user, "B old": me.user, "C in use": partner.user,
	} {
		var id string
		require.NoError(t, testDB.QueryRow(t.Context(), `
			INSERT INTO mealplans.plans (owner_user_id, name)
			VALUES ($1, $2) RETURNING id`, owner, name).Scan(&id))
		plans[name] = id
	}
	assert.Equal(t, plans["A never used"], first(me), "by name, when none is used")
	for name, day := range map[string]string{
		"B old": "2026-01-02", "C in use": "2026-12-28",
	} {
		_, err := testDB.Exec(t.Context(), `
			INSERT INTO mealplans.plan_meals
				(plan_id, meal_date, meal_slot, custom_name, servings)
			VALUES ($1, $2, 'evening', 'Soup', 2)`, plans[name], day)
		require.NoError(t, err)
	}
	assert.Equal(t, plans["C in use"], first(me))
	assert.Equal(t, plans["C in use"], first(partner))
}
