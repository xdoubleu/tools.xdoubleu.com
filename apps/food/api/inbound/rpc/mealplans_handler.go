// Package rpc serves the mealplans ConnectRPC API.
package rpc

import (
	"context"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/apps/food/api/internal/mealplans/services"
	"tools.xdoubleu.com/gen/mealplans/v1/mealplansv1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// MealPlansHandler serves the MealPlansService RPCs.
type MealPlansHandler struct {
	plans *services.PlanService
}

// NewMealPlansHandler returns a MealPlansHandler backed by plans.
func NewMealPlansHandler(plans *services.PlanService) *MealPlansHandler {
	return &MealPlansHandler{plans: plans}
}

var _ mealplansv1connect.MealPlansServiceHandler = (*MealPlansHandler)(nil)

func mealplansUser(ctx context.Context) *shareddomain.User {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
}

func userID(ctx context.Context) (string, error) {
	user := mealplansUser(ctx)
	if user == nil {
		return "", connect.Errorf(connect.CodeUnauthenticated, "user not authenticated")
	}
	return user.ID, nil
}
