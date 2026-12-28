package rpc

import (
	"context"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	shoppinglistv1 "tools.xdoubleu.com/gen/shoppinglist/v1"
	"tools.xdoubleu.com/platform/api/connecttools"
)

func (h *ShoppingListHandler) ListCategories(
	ctx context.Context,
	_ *shoppinglistv1.ListCategoriesRequest,
) (*shoppinglistv1.ListCategoriesResponse, error) {
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	categories, err := h.shopping.ListCategories(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}

	pb := make([]*shoppinglistv1.Category, len(categories))
	for i, c := range categories {
		pb[i] = &shoppinglistv1.Category{Id: c.ID, Name: c.Name}
	}
	return &shoppinglistv1.ListCategoriesResponse{
		Categories: pb,
	}, nil
}

func (h *ShoppingListHandler) CreateCategory(
	ctx context.Context,
	req *shoppinglistv1.CreateCategoryRequest,
) (*shoppinglistv1.CreateCategoryResponse, error) {
	if req.Name == "" {
		return nil, errNameRequired()
	}
	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	c, err := h.shopping.CreateCategory(ctx, userID, id, req.Name)
	if err != nil {
		return nil, mapError(err)
	}
	return &shoppinglistv1.CreateCategoryResponse{
		Category: &shoppinglistv1.Category{Id: c.ID, Name: c.Name},
	}, nil
}

func (h *ShoppingListHandler) RenameCategory(
	ctx context.Context,
	req *shoppinglistv1.RenameCategoryRequest,
) (*shoppinglistv1.RenameCategoryResponse, error) {
	if req.Name == "" {
		return nil, errNameRequired()
	}
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, errInvalidID()
	}
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	c, err := h.shopping.RenameCategory(ctx, userID, id, req.Name)
	if err != nil {
		return nil, mapError(err)
	}
	return &shoppinglistv1.RenameCategoryResponse{
		Category: &shoppinglistv1.Category{Id: c.ID, Name: c.Name},
	}, nil
}

func (h *ShoppingListHandler) DeleteCategory(
	ctx context.Context,
	req *shoppinglistv1.DeleteCategoryRequest,
) (*shoppinglistv1.DeleteCategoryResponse, error) {
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, errInvalidID()
	}
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	if err = h.shopping.DeleteCategory(ctx, userID, id); err != nil {
		return nil, mapError(err)
	}
	return &shoppinglistv1.DeleteCategoryResponse{}, nil
}

func (h *ShoppingListHandler) ListItemNames(
	ctx context.Context,
	_ *shoppinglistv1.ListItemNamesRequest,
) (*shoppinglistv1.ListItemNamesResponse, error) {
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	names, err := h.shopping.ListItemNames(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}

	categoryOf, err := h.categoryOf(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}

	pb := make([]*shoppinglistv1.ItemName, len(names))
	for i, n := range names {
		pb[i] = &shoppinglistv1.ItemName{
			Name:       n.Name,
			CategoryId: categoryOf[n.Name],
			Excluded:   n.Excluded,
			MergedInto: n.MergedInto,
		}
	}
	return &shoppinglistv1.ListItemNamesResponse{Names: pb}, nil
}

func (h *ShoppingListHandler) ListItemCategories(
	ctx context.Context,
	_ *shoppinglistv1.ListItemCategoriesRequest,
) (*shoppinglistv1.ListItemCategoriesResponse, error) {
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	items, err := h.shopping.ListItemCategories(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}

	pb := make([]*shoppinglistv1.ItemCategory, len(items))
	for i, ic := range items {
		pb[i] = &shoppinglistv1.ItemCategory{Name: ic.Name, CategoryId: ic.CategoryID}
	}
	return &shoppinglistv1.ListItemCategoriesResponse{
		Items: pb,
	}, nil
}

func (h *ShoppingListHandler) SetItemCategory(
	ctx context.Context,
	req *shoppinglistv1.SetItemCategoryRequest,
) (*shoppinglistv1.SetItemCategoryResponse, error) {
	if req.Name == "" {
		return nil, errNameRequired()
	}

	// An empty category id clears the assignment.
	categoryID := uuid.Nil
	if req.CategoryId != "" {
		parsed, err := uuid.Parse(req.CategoryId)
		if err != nil {
			return nil, errInvalidID()
		}
		categoryID = parsed
	}

	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	err = h.shopping.SetItemCategory(
		ctx, userID, req.Name, categoryID,
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &shoppinglistv1.SetItemCategoryResponse{}, nil
}

func (h *ShoppingListHandler) SetItemExcluded(
	ctx context.Context,
	req *shoppinglistv1.SetItemExcludedRequest,
) (*shoppinglistv1.SetItemExcludedResponse, error) {
	if req.Name == "" {
		return nil, errNameRequired()
	}

	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	err = h.shopping.SetItemExcluded(
		ctx, userID, req.Name, req.Excluded,
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &shoppinglistv1.SetItemExcludedResponse{}, nil
}

func (h *ShoppingListHandler) SetItemAlias(
	ctx context.Context,
	req *shoppinglistv1.SetItemAliasRequest,
) (*shoppinglistv1.SetItemAliasResponse, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, errNameRequired()
	}

	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	err = h.shopping.SetItemAlias(
		ctx, userID, req.Name, req.Canonical,
	)
	if err == nil {
		err = h.passCategoryOn(ctx, userID, req.Name)
	}
	if err != nil {
		return nil, mapError(err)
	}
	return &shoppinglistv1.SetItemAliasResponse{}, nil
}

// categoryOf returns the ID of the category of each item that has one.
func (h *ShoppingListHandler) categoryOf(
	ctx context.Context, userID string,
) (map[string]string, error) {
	categories, err := h.shopping.ListItemCategories(ctx, userID)
	if err != nil {
		return nil, err
	}
	of := make(map[string]string, len(categories))
	for _, c := range categories {
		of[c.Name] = c.CategoryID
	}
	return of, nil
}

// passCategoryOn gives what name is merged into the category of name, unless it has
// its own.
func (h *ShoppingListHandler) passCategoryOn(
	ctx context.Context, userID, name string,
) error {
	names, err := h.shopping.ListItemNames(ctx, userID)
	if err != nil {
		return err
	}
	categoryOf, err := h.categoryOf(ctx, userID)
	if err != nil {
		return err
	}
	for _, n := range names {
		if n.Name != strings.ToLower(strings.TrimSpace(name)) || n.MergedInto == "" {
			continue
		}
		category, parseErr := uuid.Parse(categoryOf[n.Name])
		if parseErr != nil || categoryOf[n.MergedInto] != "" {
			return nil //nolint:nilerr // no category to pass on
		}
		return h.shopping.SetItemCategory(ctx, userID, n.MergedInto, category)
	}
	return nil
}

func (h *ShoppingListHandler) ListIngredientUnits(
	ctx context.Context,
	_ *shoppinglistv1.ListIngredientUnitsRequest,
) (*shoppinglistv1.ListIngredientUnitsResponse, error) {
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	units, err := h.shopping.ListIngredientUnits(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}

	pb := make([]*shoppinglistv1.IngredientUnit, len(units))
	for i, u := range units {
		pb[i] = &shoppinglistv1.IngredientUnit{
			Name:      u.Name,
			Unit:      u.Unit,
			RecipeIds: u.RecipeIDs,
		}
	}
	return &shoppinglistv1.ListIngredientUnitsResponse{Units: pb}, nil
}

func errUnauthenticated() error {
	return connect.Errorf(
		connect.CodeUnauthenticated,
		"user not authenticated",
	)
}

func errNameRequired() error {
	return connect.Errorf(connect.CodeInvalidArgument, "name is required")
}

func errInvalidID() error {
	return connect.Errorf(connect.CodeInvalidArgument, "invalid ID")
}
