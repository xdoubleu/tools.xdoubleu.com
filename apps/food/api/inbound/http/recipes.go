package http

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/services"
)

// Ingredient is one line of a recipe.
type Ingredient struct {
	Name string `json:"name" maxLength:"200" pattern:"\\S"`
	Unit string `json:"unit" maxLength:"50"`

	Amount float64 `json:"amount" minimum:"0" maximum:"999999"`

	// The part of the recipe it is for, such as "Sauce".
	Group string `json:"group,omitempty" maxLength:"100"`
	// Ingredients with the same one replace each other; the first is bought.
	Alternative string `json:"alternative,omitempty" maxLength:"100"`
}

// RecipeFields is what someone fills in about a recipe.
type RecipeFields struct {
	Name         string `json:"name"         maxLength:"500"   pattern:"\\S"`
	Instructions string `json:"instructions" maxLength:"50000"`
	// How many people the amounts are for.
	BaseServings int `json:"baseServings" minimum:"1" maximum:"1000"`
	// Cooked at once: then the shopping is for this many, not for what is planned.
	BatchServings *int `json:"batchServings,omitempty" minimum:"1" maximum:"1000"`
	// Not cooked yet, so never suggested for a meal plan.
	Draft    bool   `json:"draft"`
	MealType string `json:"mealType" enum:",light_meal,main_meal"`
	Effort   string `json:"effort"   enum:",low,high"`

	Ingredients []Ingredient `json:"ingredients" maxItems:"200" nullable:"false"`
}

// Recipe is a recipe, with the amounts for a number of people.
type Recipe struct {
	RecipeFields

	ID       string `json:"id"`
	Servings int    `json:"servings"`
	// Whether the visitor made it.
	Mine bool `json:"mine"`
}

// RecipeSummary is a recipe in a list.
type RecipeSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	BaseServings int    `json:"baseServings"`
	Draft        bool   `json:"draft"`
	MealType     string `json:"mealType"     enum:",light_meal,main_meal"`
	Effort       string `json:"effort"       enum:",low,high"`
}

// Recipes is one page of the recipes, by name.
type Recipes struct {
	Recipes []RecipeSummary `json:"recipes" nullable:"false"`
	More    bool            `json:"more"`
}

type recipesQuery struct {
	MealType string `query:"mealType" enum:"light_meal,main_meal"`
	Effort   string `query:"effort"   enum:"low,high"`

	Limit  int32 `query:"limit"  minimum:"1" maximum:"200" default:"50"`
	Offset int32 `query:"offset" minimum:"0"`
}

func (h *Handler) listRecipes(
	ctx context.Context, in *recipesQuery,
) (*answer[Recipes], error) {
	recipes, more, err := h.recipes.List(
		ctx, visitor(ctx), in.MealType, in.Effort, in.Limit, in.Offset,
	)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Recipes]{Body: Recipes{
		Recipes: listOf(recipes, func(r domain.Recipe) RecipeSummary {
			return RecipeSummary{
				ID:           r.ID.String(),
				Name:         r.Name,
				BaseServings: r.BaseServings,
				Draft:        r.IsDraft,
				MealType:     r.MealType,
				Effort:       r.Effort,
			}
		}),
		More: more,
	}}, nil
}

type recipeQuery struct {
	Path

	// Without it, the amounts are as they were filled in.
	Servings int `query:"servings" minimum:"1" maximum:"1000"`
}

func (h *Handler) getRecipe(
	ctx context.Context, in *recipeQuery,
) (*answer[Recipe], error) {
	recipe, _, servings, scaled, err := h.recipes.GetScaled(
		ctx, in.id(), visitor(ctx), in.Servings,
	)
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Recipe]{Body: Recipe{
		RecipeFields: RecipeFields{
			Name:          recipe.Name,
			Instructions:  recipe.Instructions,
			BaseServings:  recipe.BaseServings,
			BatchServings: recipe.BatchServings,
			Draft:         recipe.IsDraft,
			MealType:      recipe.MealType,
			Effort:        recipe.Effort,
			Ingredients:   listOf(scaled, ingredientFrom),
		},
		ID:       recipe.ID.String(),
		Servings: servings,
		Mine:     recipe.UserID == visitor(ctx),
	}}, nil
}

func ingredientFrom(i domain.Ingredient) Ingredient {
	return Ingredient{
		Name:        i.Name,
		Amount:      i.Amount,
		Unit:        i.Unit,
		Group:       textOf(i.GroupName),
		Alternative: textOf(i.AlternativeGroup),
	}
}

func textOf(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

type newRecipe struct{ Body RecipeFields }

// Made is what was just made.
type Made struct {
	ID string `json:"id"`
}

func (h *Handler) addRecipe(
	ctx context.Context, in *newRecipe,
) (*answer[Made], error) {
	recipe, err := h.recipes.Create(ctx, visitor(ctx), in.Body.input(uuid.Nil))
	return one(ctx, h, recipe, err, func(r *domain.Recipe) Made {
		return Made{ID: r.ID.String()}
	})
}

type changedRecipe struct {
	Path

	Body RecipeFields
}

func (h *Handler) changeRecipe(
	ctx context.Context, in *changedRecipe,
) (*struct{}, error) {
	return h.done(ctx, h.recipes.Update(ctx, visitor(ctx), in.Body.input(in.id())))
}

func (h *Handler) removeRecipe(ctx context.Context, in *Path) (*struct{}, error) {
	return h.done(ctx, h.recipes.Delete(ctx, in.id(), visitor(ctx)))
}

// input is the recipe as the service takes it.
func (f RecipeFields) input(id uuid.UUID) services.RecipeInput {
	return services.RecipeInput{
		ID:            id,
		Name:          strings.TrimSpace(f.Name),
		Steps:         strings.Split(f.Instructions, "\n"),
		BaseServings:  f.BaseServings,
		BatchServings: f.BatchServings,
		IsDraft:       f.Draft,
		MealType:      f.MealType,
		Effort:        f.Effort,
		Ingredients: listOf(f.Ingredients,
			func(i Ingredient) services.IngredientInput {
				return services.IngredientInput{
					Name:             strings.TrimSpace(i.Name),
					Amount:           i.Amount,
					Unit:             i.Unit,
					GroupName:        i.Group,
					AlternativeGroup: i.Alternative,
				}
			}),
	}
}
