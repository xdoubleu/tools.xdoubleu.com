package services

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/recipes/internal/models"
	"tools.xdoubleu.com/apps/recipes/internal/repositories"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/kit/database"
)

// ErrRecipeOnMealPlan is returned when a delete is blocked by a meal plan.
var ErrRecipeOnMealPlan = repositories.ErrRecipeOnMealPlan

const errNotInFamily = "You do not have access to this recipe"

// recipesStore is the storage surface RecipeService needs.
type recipesStore interface {
	ListForFamily(
		ctx context.Context, familyID uuid.UUID, mealType, effort string, limit, offset int32,
	) ([]models.Recipe, bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Recipe, error)
	GetIngredients(ctx context.Context, id uuid.UUID) ([]models.Ingredient, error)
	Create(ctx context.Context, recipe models.Recipe) (*models.Recipe, error)
	ReplaceIngredients(
		ctx context.Context,
		id uuid.UUID,
		ingredients []models.Ingredient,
	) error
	Update(ctx context.Context, recipe models.Recipe) error
	Delete(ctx context.Context, id uuid.UUID, familyID uuid.UUID) error
}

// familyStore resolves a user's family, creating a family-of-one on demand.
type familyStore interface {
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

type RecipeService struct {
	repo   recipesStore
	family familyStore
}

func validateCategories(mealType, effort string) error {
	if !models.ValidMealType(mealType) || !models.ValidEffort(effort) {
		return app.NewBadRequestError("Unknown meal type or effort")
	}
	return nil
}

func (s *RecipeService) List(
	ctx context.Context,
	userID string,
	mealType string,
	effort string,
	limit int32,
	offset int32,
) ([]models.Recipe, bool, error) {
	if err := validateCategories(mealType, effort); err != nil {
		return nil, false, err
	}
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	return s.repo.ListForFamily(ctx, familyID, mealType, effort, limit, offset)
}

// Get returns a recipe in the user's family. All members may edit, so canEdit
// is always true once access is granted.
func (s *RecipeService) Get(
	ctx context.Context,
	id uuid.UUID,
	userID string,
) (*models.Recipe, bool, error) {
	recipe, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, false, err
	}

	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if recipe.FamilyID != familyID {
		return nil, false, app.NewForbiddenError(errNotInFamily)
	}

	ingredients, err := s.repo.GetIngredients(ctx, id)
	if err != nil {
		return nil, false, err
	}
	recipe.Ingredients = ingredients
	return recipe, true, nil
}

// GetScaled returns a family recipe with ingredients scaled to
// requestedServings (<= 0 keeps BaseServings) and the resolved count.
func (s *RecipeService) GetScaled(
	ctx context.Context,
	id uuid.UUID,
	userID string,
	requestedServings int,
) (*models.Recipe, bool, int, []models.Ingredient, error) {
	recipe, canEdit, err := s.Get(ctx, id, userID)
	if err != nil {
		return nil, false, 0, nil, err
	}

	servings := recipe.BaseServings
	if requestedServings > 0 {
		servings = requestedServings
	}

	ratio := float64(servings) / float64(recipe.BaseServings)
	scaled := make([]models.Ingredient, len(recipe.Ingredients))
	for i, ing := range recipe.Ingredients {
		scaled[i] = ing
		scaled[i].Amount = ing.Amount * ratio
	}

	return recipe, canEdit, servings, scaled, nil
}

// Create stores a recipe in the user's family. A replayed client ID returns
// the stored recipe unchanged.
func (s *RecipeService) Create(
	ctx context.Context,
	userID string,
	in RecipeInput,
	opts ...CreateOption,
) (*models.Recipe, error) {
	recipe := in.toRecipe()
	for _, opt := range opts {
		opt(&recipe)
	}
	return s.create(ctx, userID, recipe)
}

func (s *RecipeService) create(
	ctx context.Context,
	userID string,
	recipe models.Recipe,
) (*models.Recipe, error) {
	if err := validateCategories(recipe.MealType, recipe.Effort); err != nil {
		return nil, err
	}
	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return nil, err
	}
	recipe.UserID = userID
	recipe.FamilyID = familyID

	// A replayed offline create returns the stored recipe unchanged.
	if recipe.ID != uuid.Nil {
		existing, getErr := s.repo.GetByID(ctx, recipe.ID)
		switch {
		case getErr == nil && existing.FamilyID != familyID:
			return nil, database.ErrResourceNotFound
		case getErr == nil:
			existing.Ingredients, err = s.repo.GetIngredients(ctx, recipe.ID)
			if err != nil {
				return nil, err
			}
			return existing, nil
		case !errors.Is(getErr, database.ErrResourceNotFound):
			return nil, getErr
		}
	}

	created, err := s.repo.Create(ctx, recipe)
	if err != nil {
		return nil, err
	}

	if err = s.repo.ReplaceIngredients(ctx, created.ID, recipe.Ingredients); err != nil {
		return nil, err
	}
	created.Ingredients = recipe.Ingredients
	return created, nil
}

// Update replaces a family recipe's content, including its draft flag.
func (s *RecipeService) Update(
	ctx context.Context,
	userID string,
	in RecipeInput,
) error {
	return s.update(ctx, userID, in.toRecipe(), false)
}

// UpdateKeepingDraft replaces a family recipe's content but keeps its stored
// draft state (an agent edits, never publishes or unpublishes; docs/product/agents.md), and
// returns the stored result at its base servings.
func (s *RecipeService) UpdateKeepingDraft(
	ctx context.Context,
	userID string,
	in RecipeInput,
) (*ScaledRecipe, error) {
	if err := s.update(ctx, userID, in.toRecipe(), true); err != nil {
		return nil, err
	}
	recipe, canEdit, servings, scaled, err := s.GetScaled(ctx, in.ID, userID, 0)
	if err != nil {
		return nil, err
	}
	return &ScaledRecipe{
		Recipe: recipe, CanEdit: canEdit, Servings: servings, Ingredients: scaled,
	}, nil
}

func (s *RecipeService) update(
	ctx context.Context,
	userID string,
	recipe models.Recipe,
	keepDraft bool,
) error {
	if err := validateCategories(recipe.MealType, recipe.Effort); err != nil {
		return err
	}
	existing, err := s.repo.GetByID(ctx, recipe.ID)
	if err != nil {
		return err
	}

	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	if existing.FamilyID != familyID {
		return app.NewForbiddenError(errNotInFamily)
	}

	// Recipes stay attributed to their creator.
	recipe.UserID = existing.UserID
	recipe.FamilyID = existing.FamilyID
	if keepDraft {
		recipe.IsDraft = existing.IsDraft
	}
	if err = s.repo.Update(ctx, recipe); err != nil {
		return err
	}
	return s.repo.ReplaceIngredients(ctx, recipe.ID, recipe.Ingredients)
}

func (s *RecipeService) Delete(
	ctx context.Context,
	id uuid.UUID,
	userID string,
) error {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	familyID, err := s.family.EnsureFamily(ctx, userID)
	if err != nil {
		return err
	}
	if existing.FamilyID != familyID {
		return app.NewForbiddenError(errNotInFamily)
	}
	return s.repo.Delete(ctx, id, familyID)
}
