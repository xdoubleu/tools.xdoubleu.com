//nolint:exhaustruct // sparse response decoding
package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	foodmcp "tools.xdoubleu.com/apps/food/api/inbound/mcp"
	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/common/api/access"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/mcptools"
)

func recipesNewMCPSession(t *testing.T, user shareddomain.User) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()

	//nolint:exhaustruct // only Name/Version identify the test server
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	oldServer().RegisterMCPTools(mcptools.NewTools(srv, access.Of("food")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(
			ctx context.Context, method string, req mcp.Request,
		) (mcp.Result, error) {
			return next(
				context.WithValue(ctx, constants.UserContextKey, onOldServer(user)),
				method,
				req,
			)
		}
	})

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	//nolint:exhaustruct // only Name/Version identify the test client
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callTool calls a tool and decodes its JSON text into out.
func callTool(
	t *testing.T, session *mcp.ClientSession, name string, args map[string]any,
	out any,
) string {
	t.Helper()
	res, err := session.CallTool(
		t.Context(),
		//nolint:exhaustruct // name and arguments are all a call needs
		&mcp.CallToolParams{Name: name, Arguments: args},
	)
	require.NoError(t, err, name)
	require.False(t, res.IsError, name)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	if out != nil {
		require.NoError(t, json.Unmarshal([]byte(text.Text), out))
	}
	return text.Text
}

// publishRecipe marks a recipe published through the HTTP API.
func publishRecipe(t *testing.T, id string, recipe map[string]any) {
	t.Helper()
	raw, err := json.Marshal(recipe)
	require.NoError(t, err)
	ts := httptest.NewServer(testRoutes())
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(
		context.Background(), http.MethodPut, ts.URL+"/recipes/"+id,
		bytes.NewReader(raw),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, http.StatusNoContent, res.StatusCode)
}

//nolint:unparam // helper takes the caller id
func mcpUser(id string) shareddomain.User {
	//nolint:exhaustruct // only ID and AppAccess matter for the gate
	return shareddomain.User{
		ID: id, Role: shareddomain.RoleUser,
		AppAccess: []string{"food"}, Groups: []string{"food"},
	}
}

// TestMCPTools_CreateRecipeIsDraft: food_create_recipe persists through the
// same service layer as the HTTP API and defaults to a draft unless draft is
// passed explicitly.
func TestMCPTools_CreateRecipeIsDraft(t *testing.T) {
	session := recipesNewMCPSession(t, mcpUser(recipesUserID))

	created := &foodmcp.CreateRecipeResponse{}
	callTool(t, session, "food_create_recipe", map[string]any{
		"name": "Pasta pesto",
		"steps": []string{
			"1. Kook de pasta.",
			"2. Mix met de pesto.",
			"Bron: https://example.com/pasta-pesto",
		},
		"base_servings":  4,
		"batch_servings": 8,
		"meal_type":      domain.MealTypeMain,
		"effort":         domain.EffortLow,
		"ingredients": []map[string]any{
			{"name": "pasta", "amount": 400, "unit": "g"},
			{"name": "basilicum", "amount": 1, "unit": "pot", "group_name": "pesto"},
			{"name": "ui", "amount": 2},
		},
	}, created)
	assert.True(t, created.Recipe.IsDraft)
	assert.Equal(t, recipesUserID, created.Recipe.UserID)
	assert.Equal(t, domain.MealTypeMain, created.Recipe.MealType)
	assert.Equal(t, domain.EffortLow, created.Recipe.Effort)

	published := &foodmcp.CreateRecipeResponse{}
	callTool(t, session, "food_create_recipe", map[string]any{
		"name": "Soep", "steps": []string{"1. Kook de soep."},
		"base_servings": 2, "draft": false,
		"meal_type": domain.MealTypeLight, "effort": domain.EffortHigh,
		"ingredients": []map[string]any{{"name": "water", "amount": 1, "unit": "l"}},
	}, published)
	assert.False(t, published.Recipe.IsDraft)
	assert.Equal(t, domain.MealTypeLight, published.Recipe.MealType)
	assert.Equal(t, domain.EffortHigh, published.Recipe.Effort)

	got := &foodmcp.GetRecipeResponse{}
	callTool(
		t, session, "food_get_recipe", map[string]any{"id": created.Recipe.ID}, got,
	)
	recipe := got.Recipe
	assert.True(t, recipe.IsDraft)
	assert.Equal(t, "Pasta pesto", recipe.Name)
	assert.Equal(t, 4, recipe.BaseServings)
	require.NotNil(t, recipe.BatchServings)
	assert.Equal(t, 8, *recipe.BatchServings)
	assert.Equal(
		t,
		"1. Kook de pasta.\n2. Mix met de pesto.\nBron: https://example.com/pasta-pesto",
		recipe.Instructions,
	)

	require.Len(t, recipe.Ingredients, 3)
	byName := map[string]*foodmcp.Ingredient{}
	for i := range recipe.Ingredients {
		ing := &recipe.Ingredients[i]
		byName[ing.Name] = ing
	}
	assert.InDelta(t, 400, byName["pasta"].Amount, 0)
	assert.Equal(t, "g", byName["pasta"].Unit)
	assert.Nil(t, byName["pasta"].GroupName)
	require.NotNil(t, byName["basilicum"].GroupName)
	assert.Equal(t, "pesto", *byName["basilicum"].GroupName)
	assert.Equal(t, "pot", byName["basilicum"].Unit)
	assert.Empty(t, byName["ui"].Unit)

	listJSON := callTool(t, session, "food_list_recipes", map[string]any{}, nil)
	assert.Contains(t, listJSON, created.Recipe.ID)
	assert.NotContains(t, listJSON, "Kook de pasta",
		"the list tool leaves instructions to food_get_recipe")

	filtered := callTool(t, session, "food_list_recipes", map[string]any{
		"meal_type": domain.MealTypeMain, "effort": domain.EffortLow,
	}, nil)
	assert.Contains(t, filtered, created.Recipe.ID)
	assert.NotContains(t, filtered, published.Recipe.ID)
	other := callTool(t, session, "food_list_recipes", map[string]any{
		"meal_type": domain.MealTypeLight, "effort": domain.EffortHigh,
	}, nil)
	assert.NotContains(t, other, created.Recipe.ID)
	assert.Contains(t, other, published.Recipe.ID)
}

// TestMCPTools_UpdateRecipe sets categories and ingredient alternatives on an
// existing recipe through food_update_recipe, preserving its draft state.
func TestMCPTools_UpdateRecipe(t *testing.T) {
	session := recipesNewMCPSession(t, mcpUser(recipesUserID))

	created := &foodmcp.CreateRecipeResponse{}
	callTool(t, session, "food_create_recipe", map[string]any{
		"name":          "Pasta of rijst",
		"steps":         []string{"1. Kook de pasta of rijst."},
		"base_servings": 2,
		"ingredients": []map[string]any{
			{"name": "pasta", "amount": 200, "unit": "g"},
			{"name": "tomaten", "amount": 3},
		},
	}, created)
	require.True(t, created.Recipe.IsDraft)

	// Publish the recipe through the HTTP API, as the user would in the app,
	// so the update path is exercised against an already-published recipe.
	publishRecipe(t, created.Recipe.ID, map[string]any{
		"name":         "Pasta of rijst",
		"instructions": "1. Kook de pasta of rijst.",
		"baseServings": 2,
		"draft":        false,
		"mealType":     "",
		"effort":       "",
		"ingredients": []map[string]any{
			{"name": "pasta", "amount": 200, "unit": "g"},
			{"name": "tomaten", "amount": 3, "unit": ""},
		},
	})

	// The update drops "tomaten" and adds "rijst" as an alternative to pasta:
	// UpdateRecipe is a full replacement, so the omitted ingredient must go.
	got := &foodmcp.GetRecipeResponse{}
	callTool(t, session, "food_update_recipe", map[string]any{
		"id":            created.Recipe.ID,
		"name":          "Pasta of rijst",
		"steps":         []string{"1. Kook de pasta of rijst."},
		"base_servings": 2,
		"meal_type":     domain.MealTypeMain,
		"effort":        domain.EffortLow,
		"ingredients": []map[string]any{
			{"name": "pasta", "amount": 200, "unit": "g", "alternative_group": "basis"},
			{"name": "rijst", "amount": 200, "unit": "g", "alternative_group": "basis"},
		},
	}, got)
	recipe := got.Recipe
	assert.False(t, recipe.IsDraft, "update preserves published status")
	assert.Equal(t, domain.MealTypeMain, recipe.MealType)
	assert.Equal(t, domain.EffortLow, recipe.Effort)
	require.Len(t, recipe.Ingredients, 2, "omitted tomaten is removed")
	byName := map[string]*foodmcp.Ingredient{}
	for i := range recipe.Ingredients {
		ing := &recipe.Ingredients[i]
		byName[ing.Name] = ing
	}
	require.NotNil(t, byName["pasta"].AlternativeGroup)
	require.NotNil(t, byName["rijst"].AlternativeGroup)
	assert.Equal(t, "basis", *byName["pasta"].AlternativeGroup)
	assert.Equal(t, "basis", *byName["rijst"].AlternativeGroup)

	// Passing draft explicitly publishes or unpublishes the recipe.
	unpublished := &foodmcp.GetRecipeResponse{}
	callTool(t, session, "food_update_recipe", map[string]any{
		"id":            created.Recipe.ID,
		"name":          "Pasta of rijst",
		"steps":         []string{"1. Kook de pasta of rijst."},
		"base_servings": 2,
		"meal_type":     domain.MealTypeMain,
		"effort":        domain.EffortLow,
		"draft":         true,
		"ingredients": []map[string]any{
			{"name": "pasta", "amount": 200, "unit": "g"},
		},
	}, unpublished)
	assert.True(t, unpublished.Recipe.IsDraft)
}

// TestMCPTools_UpdateRecipeWithoutCaller: no authenticated user is an error.
func TestMCPTools_GetRecipeUnknownIsAnError(t *testing.T) {
	session := recipesNewMCPSession(t, mcpUser(recipesUserID))
	res, err := session.CallTool(
		t.Context(),
		//nolint:exhaustruct // name and arguments are all a call needs
		&mcp.CallToolParams{
			Name:      "food_get_recipe",
			Arguments: map[string]any{"id": uuid.NewString()},
		},
	)
	require.NoError(t, err)
	assert.True(t, res.IsError)
}

func TestMCPTools_UpdateRecipeWithoutCaller(t *testing.T) {
	//nolint:exhaustruct // empty user: gate refuses before the tool runs
	session := recipesNewMCPSession(t, shareddomain.User{})
	res, err := session.CallTool(
		t.Context(),
		//nolint:exhaustruct // name and arguments are all a call needs
		&mcp.CallToolParams{
			Name:      "food_update_recipe",
			Arguments: map[string]any{"id": "00000000-0000-0000-0000-000000000000"},
		},
	)
	if err == nil {
		assert.True(t, res.IsError)
	}
}

// TestMCPTools_WriteErrors: a failing write surfaces as a tool error.
func TestMCPTools_WriteErrors(t *testing.T) {
	session := recipesNewMCPSession(t, mcpUser(recipesUserID))
	for name, args := range map[string]map[string]any{
		"food_create_recipe": {
			"name": "x", "steps": []string{}, "base_servings": 1,
			"ingredients": []map[string]any{
				{"name": "y", "amount": 1e300, "unit": "g"},
			},
		},
		"food_update_recipe": {
			"id": "00000000-0000-0000-0000-000000000001", "name": "x",
			"steps": []string{}, "base_servings": 1,
			"ingredients": []map[string]any{}, "meal_type": "", "effort": "",
		},
	} {
		res, err := session.CallTool(
			t.Context(),
			//nolint:exhaustruct // name and arguments are all a call needs
			&mcp.CallToolParams{Name: name, Arguments: args},
		)
		require.NoError(t, err, name)
		assert.True(t, res.IsError, name)
	}
}
