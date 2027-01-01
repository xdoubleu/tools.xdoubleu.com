//nolint:exhaustruct // sparse fixtures
package mcp

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/services"
)

//nolint:funlen // one flow covers every mapper
func TestRecipeAndPlanMappers(t *testing.T) {
	id, ingID, planID := uuid.New(), uuid.New(), uuid.New()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	batch := 8
	group := "pesto"
	alt := "basis"
	recipeID := uuid.New()
	recipe := &domain.Recipe{
		ID: id, UserID: "u", Name: "Pasta", Instructions: "cook",
		BaseServings: 4, BatchServings: &batch, IsDraft: true,
		MealType: domain.MealTypeMain, Effort: domain.EffortLow,
		CreatedAt: at, UpdatedAt: at,
		Ingredients: []domain.Ingredient{{
			ID: ingID, RecipeID: id, Name: "pasta", Amount: 100, Unit: "g",
			SortOrder: 1, GroupName: &group, AlternativeGroup: &alt,
		}},
	}
	got := recipeFrom(recipe)
	assert.Equal(t, "Pasta", got.Name)
	require.NotNil(t, got.BatchServings)
	assert.Equal(t, 8, *got.BatchServings)
	require.Len(t, got.Ingredients, 1)
	assert.Equal(t, ingID.String(), got.Ingredients[0].ID)
	assert.Equal(t, group, *got.Ingredients[0].GroupName)

	empty := recipeFrom(nil)
	assert.Empty(t, empty.ID)
	assert.Empty(t, recipesFrom(nil))

	scaled := scaledRecipeResponse("u", &services.ScaledRecipe{
		Recipe: recipe, CanEdit: true, Servings: 4,
		Ingredients: []domain.Ingredient{
			{Name: "pasta", Amount: 1.5, Unit: "g"},
		},
	})
	assert.True(t, scaled.IsOwner)
	assert.True(t, scaled.CanEdit)
	require.Len(t, scaled.ScaledIngredients, 1)
	assert.Equal(t, "1½", scaled.ScaledIngredients[0].Amount)

	meal := func(withRecipe bool) domain.PlanMeal {
		m := domain.PlanMeal{
			ID: uuid.New(), PlanID: planID, MealSlot: "evening",
			CustomName: "Toast", Servings: 2, ExcludeFromShoppingList: true,
			CreatedAt: at,
		}
		m.MealDate = at
		if withRecipe {
			m.RecipeID = &recipeID
			m.RecipeName = "Pasta"
		}
		return m
	}
	mealWith, mealWithout := meal(true), meal(false)
	assert.Nil(t, planMealFrom(&mealWithout).RecipeRef)
	assert.Empty(t, planMealFrom(&mealWithout).RecipeID)
	withRef := planMealFrom(&mealWith)
	require.NotNil(t, withRef.RecipeRef)
	assert.Equal(t, recipeID.String(), withRef.RecipeRef.ID)
	assert.Equal(t, "Pasta", withRef.RecipeRef.Name)

	plan := &domain.Plan{
		ID: planID, OwnerUserID: "u", Name: "Week", CreatedAt: at, UpdatedAt: at,
		CanEdit: true, Meals: []domain.PlanMeal{mealWith, mealWithout},
		ICalHideSlots: []string{"lunch"}, ICalHidePast: true,
	}
	gotPlan := planFrom(plan)
	assert.Equal(t, "Week", gotPlan.Name)
	assert.Len(t, gotPlan.Meals, 2)
	assert.Equal(t, []string{"lunch"}, gotPlan.ICalHideSlots)
	assert.Empty(t, planFrom(nil).ID)

	plans := listPlansResponse([]domain.Plan{*plan}, true)
	assert.True(t, plans.HasMore)
	require.Len(t, plans.Plans, 1)

	windowEnd := at.Add(24 * time.Hour)
	detail := getPlanResponse(plan, "u", 2, at, windowEnd)
	assert.True(t, detail.IsOwner)
	assert.Equal(t, 1, detail.PrevOffset)
	assert.Equal(t, 3, detail.NextOffset)
	assert.Equal(t, windowEnd.Format(time.RFC3339), detail.WindowEnd)

	suggestions := suggestRecipesResponse([]domain.RecipeSuggestion{{
		RecipeID: id, Servings: 4, Fresh: true,
	}})
	require.Len(t, suggestions.Suggestions, 1)
	assert.Equal(t, id.String(), suggestions.Suggestions[0].RecipeID)
	assert.True(t, suggestions.Suggestions[0].Fresh)
}
