package http_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	foodhttp "tools.xdoubleu.com/apps/food/api/inbound/http"
)

// What someone makes stays theirs. A family only lets the others use it.
func TestLeavingAFamily(t *testing.T) {
	me, other, _ := family(t)
	mine := me.add("/recipes", pasta())
	theirs := other.add("/recipes", pasta().with("name", "Soup"))
	me.add("/shopping", body{"name": "Milk", "amount": 1, "unit": "l"})
	other.add("/shopping", body{"name": "Eggs", "amount": 6, "unit": ""})
	plan := me.plan()
	for _, recipe := range []string{mine, theirs} {
		require.Equal(t, gone, me.status(post, plan+"/meals",
			recipeMeal(today, "evening", recipe, 2)))
	}
	require.Len(t, shopping(me), 2)

	join(t, other.user)

	assert.Equal(t, []string{"Milk"}, shopping(me))
	assert.Equal(t, []string{"Eggs"}, shopping(other))
	assert.Equal(t, unknown, me.status(get, "/recipes/"+theirs, nil))
	assert.Equal(t, unknown, other.status(get, "/recipes/"+mine, nil))
	assert.Equal(t, unknown, other.status(get,
		plan+"/meals?from="+today+"&to="+tomorrow, nil))
	assert.NotEqual(t, plan, other.plan())

	// Dinner is still planned, but the recipe no longer opens.
	planned := func() map[string]string {
		names := map[string]string{}
		for _, meal := range me.meals(plan) {
			name := meal.RecipeName
			if meal.RecipeID == "" {
				name = meal.Items[0].Name
			}
			names[name] = meal.RecipeID
		}
		return names
	}
	assert.Equal(t, map[string]string{"Pasta": mine, "Soup": ""}, planned())

	// Someone who left can still throw away what is theirs.
	assert.Equal(t, gone, other.status(del, "/recipes/"+theirs, nil))
	assert.Equal(t, map[string]string{"Pasta": mine, "Soup": ""}, planned())
}

func TestJoiningAFamily(t *testing.T) {
	me, _, stranger := family(t)
	merge := func(c client, into string) {
		require.Equal(t, gone, c.status(put, "/item-names/merged",
			body{"name": "whole milk", "into": into}))
	}
	for _, c := range []client{me, stranger} {
		c.add("/shopping", body{"name": "Whole milk", "amount": 1, "unit": "l"})
	}
	merge(me, "milk")
	merge(stranger, "dairy")
	recipe := stranger.add("/recipes", pasta())

	join(t, me.user, stranger.user)

	assert.Len(t, shopping(me), 2)
	assert.Equal(t, "Pasta", read[foodhttp.Recipe](me, "/recipes/"+recipe).Name)
	// Where both chose another name, everyone keeps seeing their own.
	into := func(c client) string {
		for _, name := range read[[]foodhttp.ItemName](c, "/item-names") {
			if name.Name == "whole milk" {
				return name.MergedInto
			}
		}
		return ""
	}
	assert.Equal(t, "milk", into(me))
	assert.Equal(t, "dairy", into(stranger))
	// Choosing again settles it for both.
	merge(me, "cream")
	assert.Equal(t, "cream", into(me))
	assert.Equal(t, "cream", into(stranger))
}

func shopping(c client) []string {
	names := []string{}
	for _, item := range read[[]foodhttp.ShoppingItem](c, "/shopping") {
		names = append(names, item.Name)
	}
	return names
}
