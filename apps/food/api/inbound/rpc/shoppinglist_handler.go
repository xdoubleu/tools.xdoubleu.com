package rpc

import (
	"context"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	fmtamount "tools.xdoubleu.com/apps/food/api/inbound/amount"
	"tools.xdoubleu.com/apps/food/api/internal/shoppinglist/services"
	shoppinglistv1 "tools.xdoubleu.com/gen/shoppinglist/v1"
	"tools.xdoubleu.com/gen/shoppinglist/v1/shoppinglistv1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/connecttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// ShoppingListHandler serves the ShoppingListService RPCs.
type ShoppingListHandler struct {
	shopping *services.ShoppingService
}

// NewShoppingListHandler returns a ShoppingListHandler backed by svc.
func NewShoppingListHandler(svc *services.ShoppingService) *ShoppingListHandler {
	return &ShoppingListHandler{shopping: svc}
}

var _ shoppinglistv1connect.ShoppingListServiceHandler = (*ShoppingListHandler)(nil)

func shoppinglistUser(ctx context.Context) *shareddomain.User {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
}

// callerID returns the authenticated caller's user ID.
func (h *ShoppingListHandler) callerID(ctx context.Context) (string, error) {
	user := shoppinglistUser(ctx)
	if user == nil {
		return "", errUnauthenticated()
	}
	return user.ID, nil
}

func mapError(err error) error {
	return connecttools.MapError(
		err,
		connecttools.Code(services.ErrSelfAlias, connect.CodeInvalidArgument),
	)
}

func (h *ShoppingListHandler) GetCustomList(
	ctx context.Context,
	_ *shoppinglistv1.GetCustomListRequest,
) (*shoppinglistv1.GetCustomListResponse, error) {
	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	items, err := h.shopping.GetCustomList(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}

	pb := make([]*shoppinglistv1.ShoppingItem, len(items))
	for i, item := range items {
		pb[i] = &shoppinglistv1.ShoppingItem{
			Id:     item.ID,
			Name:   item.Name,
			Amount: fmtamount.Format(item.Amount),
			Unit:   item.Unit,
		}
	}

	return &shoppinglistv1.GetCustomListResponse{Items: pb}, nil
}

func (h *ShoppingListHandler) CreateShoppingItem(
	ctx context.Context,
	req *shoppinglistv1.CreateShoppingItemRequest,
) (*shoppinglistv1.CreateShoppingItemResponse, error) {
	if req.Name == "" {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"name is required",
		)
	}

	amount, err := strconv.ParseFloat(req.Amount, 64)
	if err != nil || amount < 0 {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"amount must be a non-negative number",
		)
	}

	id, err := connecttools.ParseClientID(req.Id)
	if err != nil {
		return nil, err
	}

	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	item, err := h.shopping.AddItem(
		ctx, userID, id, req.Name, req.Unit, amount,
	)
	if err != nil {
		return nil, mapError(err)
	}

	return &shoppinglistv1.CreateShoppingItemResponse{
		Item: &shoppinglistv1.ShoppingItem{
			Id:     item.ID,
			Name:   item.Name,
			Amount: fmtamount.Format(item.Amount),
			Unit:   item.Unit,
		},
	}, nil
}

func (h *ShoppingListHandler) UpdateShoppingItem(
	ctx context.Context,
	req *shoppinglistv1.UpdateShoppingItemRequest,
) (*shoppinglistv1.UpdateShoppingItemResponse, error) {
	itemID, err := uuid.Parse(req.ItemId)
	if err != nil {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"invalid item ID",
		)
	}

	if req.Name == "" {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"name is required",
		)
	}

	amount, err := strconv.ParseFloat(req.Amount, 64)
	if err != nil || amount < 0 {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"amount must be a non-negative number",
		)
	}

	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	item, err := h.shopping.UpdateItem(
		ctx, userID, itemID, req.Name, req.Unit, amount,
	)
	if err != nil {
		return nil, mapError(err)
	}

	return &shoppinglistv1.UpdateShoppingItemResponse{
		Item: &shoppinglistv1.ShoppingItem{
			Id:     item.ID,
			Name:   item.Name,
			Amount: fmtamount.Format(item.Amount),
			Unit:   item.Unit,
		},
	}, nil
}

func (h *ShoppingListHandler) DeleteShoppingItem(
	ctx context.Context,
	req *shoppinglistv1.DeleteShoppingItemRequest,
) (*shoppinglistv1.DeleteShoppingItemResponse, error) {
	itemID, err := uuid.Parse(req.ItemId)
	if err != nil {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"invalid item ID",
		)
	}

	userID, err := h.callerID(ctx)
	if err != nil {
		return nil, err
	}

	if err = h.shopping.DeleteItem(ctx, userID, itemID); err != nil {
		return nil, mapError(err)
	}

	return &shoppinglistv1.DeleteShoppingItemResponse{}, nil
}

func (h *ShoppingListHandler) GetMealPlanExportItems(
	ctx context.Context,
	req *shoppinglistv1.GetMealPlanExportItemsRequest,
) (*shoppinglistv1.GetMealPlanExportItemsResponse, error) {
	user := shoppinglistUser(ctx)
	if user == nil {
		return nil, connect.Errorf(
			connect.CodeUnauthenticated,
			"user not authenticated",
		)
	}

	planID, err := uuid.Parse(req.PlanId)
	if err != nil {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"invalid plan ID",
		)
	}

	today, end, pastSlots := services.ExportWindow(time.Now().UTC())

	items, err := h.shopping.GetMealPlanExportItems(
		ctx, planID, user.ID, today, end, pastSlots, req.ExcludedGroups,
	)
	if err != nil {
		return nil, mapError(err)
	}

	pb := make([]*shoppinglistv1.ShoppingItem, len(items))
	for i, item := range items {
		pb[i] = &shoppinglistv1.ShoppingItem{
			Name:       item.Name,
			Amount:     fmtamount.Format(item.Amount),
			Unit:       item.Unit,
			RecipeName: item.RecipeName,
			GroupName:  item.GroupName,
		}
	}

	return &shoppinglistv1.GetMealPlanExportItemsResponse{
		Items: pb,
	}, nil
}

func (h *ShoppingListHandler) GetPlanIngredientGroups(
	ctx context.Context,
	req *shoppinglistv1.GetPlanIngredientGroupsRequest,
) (*shoppinglistv1.GetPlanIngredientGroupsResponse, error) {
	user := shoppinglistUser(ctx)
	if user == nil {
		return nil, connect.Errorf(
			connect.CodeUnauthenticated,
			"user not authenticated",
		)
	}

	planID, err := uuid.Parse(req.PlanId)
	if err != nil {
		return nil, connect.Errorf(
			connect.CodeInvalidArgument,
			"invalid plan ID",
		)
	}

	today, end, pastSlots := services.ExportWindow(time.Now().UTC())

	groups, err := h.shopping.GetPlanIngredientGroups(
		ctx, planID, user.ID, today, end, pastSlots,
	)
	if err != nil {
		return nil, mapError(err)
	}

	pb := make([]*shoppinglistv1.PlanIngredientGroup, len(groups))
	for i, g := range groups {
		pb[i] = &shoppinglistv1.PlanIngredientGroup{
			RecipeName: g.RecipeName,
			GroupName:  g.GroupName,
		}
	}

	return &shoppinglistv1.GetPlanIngredientGroupsResponse{
		Groups: pb,
	}, nil
}
