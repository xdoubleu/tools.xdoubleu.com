package http

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
)

// Named is something with only a name: a meal plan, a category or a store.
type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Name is the name something gets.
type Name struct {
	Name string `json:"name" maxLength:"200" pattern:"\\S"`
}

func (n Name) trimmed() string { return strings.TrimSpace(n.Name) }

type renamed struct {
	Path

	Body Name
}

// MealContent is what a meal is: a recipe, or items without one.
type MealContent struct {
	// Empty for items.
	RecipeID string `json:"recipeId"`
	// Only of a recipe.
	Servings int `json:"servings" minimum:"1" maximum:"1000"`

	// Empty for a recipe.
	Items []Item `json:"items" maxItems:"100" nullable:"false"`
	// Its items stay off the shopping list, such as dinner with friends.
	Event bool `json:"event"`
}

// Meal is a planned meal. More than one can be at the same moment.
type Meal struct {
	Moment
	MealContent

	ID         string `json:"id"`
	RecipeName string `json:"recipeName"`
}

// Moment is when a meal is.
type Moment struct {
	Day  Day    `json:"day"  format:"date"`
	Slot string `json:"slot"               enum:"breakfast,noon,evening"`
}

// Suggestion is a recipe that fits a moment.
type Suggestion struct {
	RecipeID string `json:"recipeId"`
	Servings int    `json:"servings"`
	// Rarely or never planned, instead of often at this moment of the week.
	Fresh bool `json:"fresh"`
}

// maxPlans is more than any family has. Most have the one that is made for them.
const maxPlans = 200

func (h *Handler) listPlans(
	ctx context.Context, _ *struct{},
) (*answers[Named], error) {
	plans, _, err := h.plans.List(ctx, visitor(ctx), maxPlans, 0)
	return many(ctx, h, plans, err, func(p domain.Plan) Named {
		return Named{ID: p.ID.String(), Name: p.Name}
	})
}

func (h *Handler) renamePlan(ctx context.Context, in *renamed) (*struct{}, error) {
	// The rest of the plan, such as what its calendar shows, stays as it is.
	plan, err := h.plans.Get(ctx, in.id(), visitor(ctx))
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	plan.Name = in.Body.trimmed()
	return h.done(ctx, h.plans.Update(ctx, visitor(ctx), *plan))
}

type mealsQuery struct {
	Path

	From Day `query:"from" required:"true" format:"date"`
	// The last day, which is in the answer too.
	To Day `query:"to" required:"true" format:"date"`
}

func (h *Handler) listMeals(
	ctx context.Context, in *mealsQuery,
) (*answers[Meal], error) {
	meals, err := h.plans.GetMeals(
		ctx, in.id(), visitor(ctx), time.Time(in.From), time.Time(in.To),
	)
	return many(ctx, h, meals, err, mealFrom)
}

func mealFrom(m domain.PlanMeal) Meal {
	recipeID := ""
	if m.RecipeID != nil {
		recipeID = m.RecipeID.String()
	}
	return Meal{
		Moment: Moment{Day: Day(m.MealDate), Slot: m.MealSlot},
		MealContent: MealContent{
			RecipeID: recipeID,
			Servings: m.Servings,
			Items:    readItems(m.CustomName),
			Event:    m.ExcludeFromShoppingList,
		},
		ID:         m.ID.String(),
		RecipeName: m.RecipeName,
	}
}

// meal is the content as the service takes it.
func (c MealContent) meal() domain.PlanMeal {
	//nolint:exhaustruct // the service and the caller fill in the rest
	meal := domain.PlanMeal{Servings: c.Servings, ExcludeFromShoppingList: c.Event}
	if c.RecipeID == "" {
		meal.CustomName = writeItems(c.Items)
		return meal
	}
	recipeID := idOf(c.RecipeID)
	meal.RecipeID = &recipeID
	return meal
}

type newMeal struct {
	Path

	Body struct {
		Moment
		MealContent
	}
}

func (h *Handler) addMeal(ctx context.Context, in *newMeal) (*struct{}, error) {
	meal := in.Body.meal()
	meal.MealDate, meal.MealSlot = time.Time(in.Body.Day), in.Body.Slot
	return h.done(ctx, h.plans.CreateMeal(ctx, in.id(), visitor(ctx), meal))
}

// MealPath is the address of a meal in a plan.
type MealPath struct {
	Path

	Meal string `path:"meal"`
}

func (p MealPath) mealID() uuid.UUID { return idOf(p.Meal) }

type changedMeal struct {
	MealPath

	Body MealContent
}

func (h *Handler) changeMeal(
	ctx context.Context, in *changedMeal,
) (*struct{}, error) {
	meal := in.Body.meal()
	meal.ID = in.mealID()
	return h.done(ctx, h.plans.UpdateMeal(ctx, in.id(), visitor(ctx), meal))
}

func (h *Handler) removeMeal(ctx context.Context, in *MealPath) (*struct{}, error) {
	return h.done(ctx, h.plans.DeleteMeal(ctx, in.mealID(), in.id(), visitor(ctx)))
}

type movedMeal struct {
	MealPath

	Body Moment
}

func (h *Handler) moveMeal(ctx context.Context, in *movedMeal) (*struct{}, error) {
	return h.done(ctx, h.plans.MoveMeal(
		ctx, in.mealID(), in.id(), visitor(ctx), time.Time(in.Body.Day), in.Body.Slot,
	))
}

type momentQuery struct {
	Path

	Day  Day    `query:"day"  required:"true" format:"date"`
	Slot string `query:"slot" required:"true"               enum:"breakfast,noon,evening"`
}

func (h *Handler) suggest(
	ctx context.Context, in *momentQuery,
) (*answers[Suggestion], error) {
	found, err := h.plans.SuggestRecipes(
		ctx, in.id(), visitor(ctx), time.Time(in.Day), in.Slot,
	)
	return many(ctx, h, found, err, func(s domain.RecipeSuggestion) Suggestion {
		return Suggestion{
			RecipeID: s.RecipeID.String(), Servings: s.Servings, Fresh: s.Fresh,
		}
	})
}
