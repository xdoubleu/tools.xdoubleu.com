package mcp

import (
	"time"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/platform/api/connecttools"
)

const msgRecipeOnMealPlan = "This recipe is used in a meal plan; remove it there first."

func mapError(err error) error {
	return connecttools.MapError(
		err,
		connecttools.CodeWithMessage(
			services.ErrRecipeOnMealPlan,
			connect.CodeFailedPrecondition,
			msgRecipeOnMealPlan,
		),
		connecttools.Code(services.ErrVideoInstagram, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrVideoUnsupportedURL, connect.CodeInvalidArgument),
		connecttools.Code(services.ErrVideoNotFound, connect.CodeNotFound),
		connecttools.Code(services.ErrVideoFetch, connect.CodeUnavailable),
	)
}

// Ingredient is one line of a recipe.
type Ingredient struct {
	ID               string  `json:"id"`
	RecipeID         string  `json:"recipe_id"`
	Name             string  `json:"name"`
	Amount           float64 `json:"amount"`
	Unit             string  `json:"unit"`
	SortOrder        int     `json:"sort_order"`
	GroupName        *string `json:"group_name,omitempty"`
	AlternativeGroup *string `json:"alternative_group,omitempty"`
}

// ScaledIngredient is an ingredient amount scaled and written as a fraction.
type ScaledIngredient struct {
	Name   string `json:"name"`
	Amount string `json:"amount"`
	Unit   string `json:"unit"`
}

// Recipe is a recipe as the MCP tools return it.
type Recipe struct {
	ID            string       `json:"id"`
	UserID        string       `json:"user_id"`
	Name          string       `json:"name"`
	Instructions  string       `json:"instructions"`
	BaseServings  int          `json:"base_servings"`
	BatchServings *int         `json:"batch_servings,omitempty"`
	IsDraft       bool         `json:"is_draft"`
	MealType      string       `json:"meal_type"`
	Effort        string       `json:"effort"`
	CreatedAt     string       `json:"created_at"`
	UpdatedAt     string       `json:"updated_at"`
	Ingredients   []Ingredient `json:"ingredients"`
}

type ListRecipesResponse struct {
	Recipes []Recipe `json:"recipes"`
	HasMore bool     `json:"has_more"`
}

type GetRecipeResponse struct {
	Recipe            Recipe             `json:"recipe"`
	Servings          int                `json:"servings"`
	IsOwner           bool               `json:"is_owner"`
	ScaledIngredients []ScaledIngredient `json:"scaled_ingredients"`
	CanEdit           bool               `json:"can_edit"`
}

type CreateRecipeResponse struct {
	Recipe Recipe `json:"recipe"`
}

type Video struct {
	Platform    string `json:"platform"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type RecipeRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PlanMeal struct {
	ID                      string     `json:"id"`
	PlanID                  string     `json:"plan_id"`
	MealDate                string     `json:"meal_date"`
	MealSlot                string     `json:"meal_slot"`
	RecipeID                string     `json:"recipe_id"`
	CustomName              string     `json:"custom_name"`
	Servings                int        `json:"servings"`
	ExcludeFromShoppingList bool       `json:"exclude_from_shopping_list"`
	RecipeRef               *RecipeRef `json:"recipe_ref,omitempty"`
	CreatedAtMicros         int64      `json:"created_at_micros"`
}

type Plan struct {
	ID            string     `json:"id"`
	OwnerUserID   string     `json:"owner_user_id"`
	Name          string     `json:"name"`
	CreatedAt     string     `json:"created_at"`
	UpdatedAt     string     `json:"updated_at"`
	CanEdit       bool       `json:"can_edit"`
	Meals         []PlanMeal `json:"meals"`
	ICalHideSlots []string   `json:"ical_hide_slots"`
	ICalHidePast  bool       `json:"ical_hide_past"`
}

type ListPlansResponse struct {
	Plans   []Plan `json:"plans"`
	HasMore bool   `json:"has_more"`
}

type GetPlanResponse struct {
	Plan        Plan   `json:"plan"`
	IsOwner     bool   `json:"is_owner"`
	Offset      int    `json:"offset"`
	PrevOffset  int    `json:"prev_offset"`
	NextOffset  int    `json:"next_offset"`
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
}

type RecipeSuggestion struct {
	RecipeID string `json:"recipe_id"`
	Servings int    `json:"servings"`
	Fresh    bool   `json:"fresh"`
}

type SuggestRecipesResponse struct {
	Suggestions []RecipeSuggestion `json:"suggestions"`
}

type ShoppingItem struct {
	Name       string `json:"name"`
	Amount     string `json:"amount"`
	Unit       string `json:"unit"`
	ID         string `json:"id"`
	RecipeName string `json:"recipe_name"`
	GroupName  string `json:"group_name"`
}

type GetCustomListResponse struct {
	Items []ShoppingItem `json:"items"`
}

type GetMealPlanExportItemsResponse struct {
	Items []ShoppingItem `json:"items"`
}

type PlanIngredientGroup struct {
	RecipeName string `json:"recipe_name"`
	GroupName  string `json:"group_name"`
}

type GetPlanIngredientGroupsResponse struct {
	Groups []PlanIngredientGroup `json:"groups"`
}

type ItemName struct {
	Name       string `json:"name"`
	CategoryID string `json:"category_id"`
	Excluded   bool   `json:"excluded"`
	MergedInto string `json:"merged_into"`
}

type ListItemNamesResponse struct {
	Names []ItemName `json:"names"`
}

type IngredientUnit struct {
	Name      string   `json:"name"`
	Unit      string   `json:"unit"`
	RecipeIDs []string `json:"recipe_ids"`
}

type ListIngredientUnitsResponse struct {
	Units []IngredientUnit `json:"units"`
}

func recipeFrom(r *domain.Recipe) Recipe {
	if r == nil {
		var empty Recipe
		return empty
	}
	ingredients := make([]Ingredient, len(r.Ingredients))
	for i := range r.Ingredients {
		ing := &r.Ingredients[i]
		ingredients[i] = Ingredient{
			ID:               ing.ID.String(),
			RecipeID:         ing.RecipeID.String(),
			Name:             ing.Name,
			Amount:           ing.Amount,
			Unit:             ing.Unit,
			SortOrder:        ing.SortOrder,
			GroupName:        ing.GroupName,
			AlternativeGroup: ing.AlternativeGroup,
		}
	}
	return Recipe{
		ID:            r.ID.String(),
		UserID:        r.UserID,
		Name:          r.Name,
		Instructions:  r.Instructions,
		BaseServings:  r.BaseServings,
		BatchServings: r.BatchServings,
		IsDraft:       r.IsDraft,
		MealType:      r.MealType,
		Effort:        r.Effort,
		CreatedAt:     r.CreatedAt.Format(time.RFC3339),
		UpdatedAt:     r.UpdatedAt.Format(time.RFC3339),
		Ingredients:   ingredients,
	}
}

func recipesFrom(list []domain.Recipe) []Recipe {
	out := make([]Recipe, len(list))
	for i := range list {
		out[i] = recipeFrom(&list[i])
	}
	return out
}

func scaledRecipeResponse(userID string, s *services.ScaledRecipe) *GetRecipeResponse {
	scaled := make([]ScaledIngredient, len(s.Ingredients))
	for i, ing := range s.Ingredients {
		scaled[i] = ScaledIngredient{
			Name:   ing.Name,
			Amount: ToFraction(ing.Amount),
			Unit:   ing.Unit,
		}
	}
	return &GetRecipeResponse{
		Recipe:            recipeFrom(s.Recipe),
		Servings:          s.Servings,
		IsOwner:           s.Recipe.UserID == userID,
		ScaledIngredients: scaled,
		CanEdit:           s.CanEdit,
	}
}

func planMealFrom(m *domain.PlanMeal) PlanMeal {
	recipeID := ""
	if m.RecipeID != nil {
		recipeID = m.RecipeID.String()
	}
	pm := PlanMeal{
		ID:                      m.ID.String(),
		PlanID:                  m.PlanID.String(),
		MealDate:                m.MealDate.Format(time.DateOnly),
		MealSlot:                m.MealSlot,
		RecipeID:                recipeID,
		CustomName:              m.CustomName,
		Servings:                m.Servings,
		ExcludeFromShoppingList: m.ExcludeFromShoppingList,
		RecipeRef:               nil,
		CreatedAtMicros:         m.CreatedAt.UnixMicro(),
	}
	if m.RecipeID != nil && m.RecipeName != "" {
		pm.RecipeRef = &RecipeRef{ID: recipeID, Name: m.RecipeName}
	}
	return pm
}

func planFrom(p *domain.Plan) Plan {
	if p == nil {
		var empty Plan
		return empty
	}
	meals := make([]PlanMeal, len(p.Meals))
	for i := range p.Meals {
		meals[i] = planMealFrom(&p.Meals[i])
	}
	hideSlots := make([]string, len(p.ICalHideSlots))
	copy(hideSlots, p.ICalHideSlots)
	return Plan{
		ID:            p.ID.String(),
		OwnerUserID:   p.OwnerUserID,
		Name:          p.Name,
		CreatedAt:     p.CreatedAt.Format(time.RFC3339),
		UpdatedAt:     p.UpdatedAt.Format(time.RFC3339),
		CanEdit:       p.CanEdit,
		Meals:         meals,
		ICalHideSlots: hideSlots,
		ICalHidePast:  p.ICalHidePast,
	}
}

func listPlansResponse(list []domain.Plan, hasMore bool) *ListPlansResponse {
	plans := make([]Plan, len(list))
	for i := range list {
		plans[i] = planFrom(&list[i])
	}
	return &ListPlansResponse{Plans: plans, HasMore: hasMore}
}

func getPlanResponse(
	plan *domain.Plan,
	userID string,
	offset int,
	windowStart, windowEnd time.Time,
) *GetPlanResponse {
	return &GetPlanResponse{
		Plan:        planFrom(plan),
		IsOwner:     plan.OwnerUserID == userID,
		Offset:      offset,
		PrevOffset:  offset - 1,
		NextOffset:  offset + 1,
		WindowStart: windowStart.Format(time.RFC3339),
		WindowEnd:   windowEnd.Format(time.RFC3339),
	}
}

func suggestRecipesResponse(
	suggestions []domain.RecipeSuggestion,
) *SuggestRecipesResponse {
	out := make([]RecipeSuggestion, len(suggestions))
	for i, s := range suggestions {
		out[i] = RecipeSuggestion{
			RecipeID: s.RecipeID.String(),
			Servings: s.Servings,
			Fresh:    s.Fresh,
		}
	}
	return &SuggestRecipesResponse{Suggestions: out}
}
