package domain

import (
	"errors"
)

type Store struct {
	ID   string
	Name string
}

type ShoppingItem struct {
	ID         string
	Name       string
	Amount     float64
	Unit       string
	RecipeName string
	GroupName  string
}

type PlanIngredientGroup struct {
	RecipeName string
	GroupName  string
}

type Category struct {
	ID   string
	Name string
}

// ItemName is a distinct normalized name known for a family with its category
// (empty when unassigned). Excluded is true when it survives only via
// meal-plan entries flagged exclude_from_shopping_list. MergedInto is the
// canonical name it exports as, empty when not an alias.
type ItemName struct {
	Name       string
	CategoryID string
	Excluded   bool
	MergedInto string
}

// ItemCategory is a raw catalog entry mapping a normalized name to a category.
type ItemCategory struct {
	Name       string
	CategoryID string
}

// ErrSelfAlias is returned when an item would be merged into itself.
var ErrSelfAlias = errors.New("can't merge an item into itself")

// IngredientUnit is a unit the family's recipes use for an alias-resolved
// ingredient name, with the recipes using it.
type IngredientUnit struct {
	Name      string
	Unit      string
	RecipeIDs []string
}
