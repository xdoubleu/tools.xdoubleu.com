package domain

import "errors"

// ErrRecipeOnMealPlan is returned when a delete is blocked by a meal plan.
var ErrRecipeOnMealPlan = errors.New("recipe is used in a meal plan")
