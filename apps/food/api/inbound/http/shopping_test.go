package http_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	foodhttp "tools.xdoubleu.com/apps/food/api/inbound/http"
)

func TestShoppingList(t *testing.T) {
	me, other, stranger := family(t)
	milk := body{"name": " Milk ", "amount": 1.5, "unit": " l "}
	path := "/shopping/" + me.add("/shopping", milk)

	items := read[[]foodhttp.ShoppingItem](other, "/shopping")
	require.Len(t, items, 1)
	assert.Equal(t, foodhttp.Item{Name: "Milk", Amount: 1.5, Unit: "l"}, items[0].Item)
	assert.Empty(t, read[[]foodhttp.ShoppingItem](stranger, "/shopping"))

	changed := want[foodhttp.ShoppingItem](other, ok, put, path,
		body{"name": "Oat milk", "amount": 2, "unit": ""})
	assert.Equal(t, "Oat milk", changed.Name)

	for _, missing := range []string{path, "/shopping/none"} {
		assert.Equal(t, unknown, stranger.status(put, missing, milk))
		assert.Equal(t, unknown, stranger.status(del, missing, nil))
	}
	for _, wrong := range []body{
		{"name": " ", "amount": 1, "unit": ""},
		{"name": "Milk", "amount": -1, "unit": ""},
		{"name": "Milk", "amount": "one", "unit": ""},
	} {
		assert.Equal(t, refused, me.status(post, "/shopping", wrong))
	}
	assert.Equal(t, gone, me.status(del, path, nil))
	assert.Empty(t, read[[]foodhttp.ShoppingItem](me, "/shopping"))
}

func TestIngredientsOfTheComingMeals(t *testing.T) {
	me, _, _ := family(t)
	plan := me.plan()
	recipe := me.add("/recipes", pasta())
	for _, meal := range []body{
		recipeMeal(today, "breakfast", recipe, 1),
		recipeMeal(tomorrow, "noon", recipe, 3),
		// Before and after the two weeks.
		recipeMeal("2029-12-27", "evening", recipe, 9),
		recipeMeal("2030-01-11", "noon", recipe, 9),
		itemMeal(today, "noon", false, body{"name": "Ice", "amount": 2, "unit": ""}),
		itemMeal(today, "noon", true, body{"name": "Party", "amount": 0, "unit": ""}),
	} {
		require.Equal(t, gone, me.status(post, plan+"/meals", meal))
	}
	assert.Equal(t, []foodhttp.Group{{RecipeName: "Pasta", Name: "Sauce"}},
		read[[]foodhttp.Group](me, plan+"/ingredient-groups"))

	needed := func(query string) map[string]float64 {
		amounts := map[string]float64{}
		for _, i := range read[[]foodhttp.PlannedItem](me, plan+"/ingredients"+query) {
			amounts[i.RecipeName+"/"+i.Group+"/"+i.Name] = i.Amount
		}
		return amounts
	}
	assert.Equal(t, map[string]float64{
		"Pasta//spaghetti": 400, "Pasta/Sauce/tomato": 3, "Pasta//basil": 2, "//ice": 2,
	}, needed(""))
	assert.NotContains(t, needed("?without=Sauce&without=Other"), "Pasta/Sauce/tomato")
}

func TestItemNames(t *testing.T) {
	me, other, stranger := family(t)
	me.add("/shopping", body{"name": "Milk", "amount": 1, "unit": "l"})
	me.add("/shopping", body{"name": "Whole milk", "amount": 1, "unit": "l"})
	names := func(c client) []foodhttp.ItemName {
		return read[[]foodhttp.ItemName](c, "/item-names")
	}

	assert.Equal(t, gone, me.status(put, "/item-names/merged",
		body{"name": "whole milk", "into": "milk"}))
	assert.Equal(t, []foodhttp.ItemName{
		{Name: "milk", Excluded: false, MergedInto: ""},
		{Name: "whole milk", Excluded: false, MergedInto: "milk"},
	}, names(me))
	assert.Equal(t, names(me), names(other))
	assert.Empty(t, names(stranger))

	assert.Equal(t, refused, me.status(put, "/item-names/merged",
		body{"name": "milk", "into": "Milk"}))

	assert.Equal(t, gone, me.status(put, "/item-names/merged",
		body{"name": "whole milk", "into": ""}))
	assert.Empty(t, names(me)[1].MergedInto)

	excluded := body{"name": "milk", "excluded": true}
	assert.Equal(t, gone, stranger.status(put, "/item-names/excluded", excluded))
	assert.Len(t, names(me), 2)
	assert.Equal(t, gone, me.status(put, "/item-names/excluded", excluded))
	assert.Len(t, names(me), 1)
}

func TestIngredientUnits(t *testing.T) {
	me, _, stranger := family(t)
	recipe := me.add("/recipes", pasta())
	assert.Contains(t, read[[]foodhttp.IngredientUnit](me, "/ingredient-units"),
		foodhttp.IngredientUnit{
			Name: "spaghetti", Unit: "g", RecipeIDs: []string{recipe},
		})
	assert.Empty(t, read[[]foodhttp.IngredientUnit](stranger, "/ingredient-units"))
}
