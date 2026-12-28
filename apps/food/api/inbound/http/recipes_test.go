package http_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	foodhttp "tools.xdoubleu.com/apps/food/api/inbound/http"
)

func TestRecipe(t *testing.T) {
	me, other, stranger := family(t)
	path := "/recipes/" + me.add("/recipes", pasta())

	got := read[foodhttp.Recipe](me, path)
	assert.Equal(t, "Pasta", got.Name)
	assert.Equal(t, "Boil.\nStir.", got.Instructions)
	assert.Equal(t, 2, got.Servings)
	assert.True(t, got.Mine)
	require.Len(t, got.Ingredients, 4)
	assert.Equal(t, "Sauce", got.Ingredients[1].Group)
	assert.Equal(t, "herb", got.Ingredients[3].Alternative)

	// The family sees it, and for more people.
	got = read[foodhttp.Recipe](other, path+"?servings=4")
	assert.False(t, got.Mine)
	assert.Equal(t, 4, got.Servings)
	assert.Equal(t, 2, got.BaseServings)
	assert.InDelta(t, 3, got.Ingredients[1].Amount, 0)

	assert.Equal(t, gone,
		other.status(put, path, pasta().with("name", "Ragu").with("batchServings", 8)))
	got = read[foodhttp.Recipe](me, path)
	assert.Equal(t, "Ragu", got.Name)
	require.NotNil(t, got.BatchServings)
	assert.Equal(t, 8, *got.BatchServings)
	assert.True(t, got.Mine)

	// Someone else can't even see that it exists.
	for _, missing := range []string{path, "/recipes/none"} {
		assert.Equal(t, unknown, stranger.status(get, missing, nil))
		assert.Equal(t, unknown, stranger.status(put, missing, pasta()))
		assert.Equal(t, unknown, stranger.status(del, missing, nil))
	}
	assert.Equal(t, "Ragu", read[foodhttp.Recipe](me, path).Name)

	assert.Equal(t, gone, me.status(del, path, nil))
	assert.Equal(t, unknown, me.status(get, path, nil))
}

func TestRecipes(t *testing.T) {
	me, other, stranger := family(t)
	assert.Empty(t, read[foodhttp.Recipes](me, "/recipes").Recipes)
	me.add("/recipes", pasta())
	other.add("/recipes", pasta().with("name", "Soup").
		with("mealType", "light_meal").with("effort", "").with("draft", true))

	names := func(c client, query string) []string {
		var names []string
		for _, r := range read[foodhttp.Recipes](c, "/recipes"+query).Recipes {
			names = append(names, r.Name)
		}
		return names
	}
	assert.Equal(t, []string{"Pasta", "Soup"}, names(me, ""))
	assert.Equal(t, []string{"Soup"}, names(me, "?mealType=light_meal"))
	assert.Equal(t, []string{"Pasta"}, names(me, "?effort=low"))
	assert.Equal(t, []string{"Soup"}, names(me, "?offset=1"))
	assert.True(t, read[foodhttp.Recipes](me, "/recipes?limit=1").More)
	assert.Empty(t, names(stranger, ""))
	assert.Equal(t, refused, me.status(get, "/recipes?mealType=big", nil))
}

func TestRecipeFieldsAreChecked(t *testing.T) {
	me, _, _ := family(t)
	for field, wrong := range map[string]any{
		"name":          " ",
		"baseServings":  0,
		"batchServings": 0,
		"mealType":      "big",
		"effort":        "some",
		"ingredients":   []body{{"name": "Salt", "amount": -1, "unit": ""}},
	} {
		assert.Equal(t, refused,
			me.status(post, "/recipes", pasta().with(field, wrong)), field)
	}
}
