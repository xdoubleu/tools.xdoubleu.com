// Package http serves the API of Food.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/app"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/rest"
)

// Handler serves the recipes, meal plans and shopping list of the visitor's
// family, and the visitor's own stores.
type Handler struct {
	recipes  *services.RecipeService
	plans    *services.PlanService
	shopping *services.ShoppingService
	now      func() time.Time
	errors   rest.Errors
}

// New returns the handler on the services' rules. now is the clock that says
// which planned meals are still to shop for.
func New(
	all *services.Services, logger *slog.Logger, now func() time.Time,
) *Handler {
	return &Handler{
		recipes:  all.Recipes,
		plans:    all.Plans,
		shopping: all.Shopping,
		now:      now,
		errors: rest.NewErrors(
			logger,
			rest.Status{
				Err: services.ErrRecipeOnMealPlan, Status: http.StatusConflict,
			},
			rest.Status{
				Err: services.ErrSelfAlias, Status: http.StatusUnprocessableEntity,
			},
		),
	}
}

// Owned adds the routes. The services let each visitor reach only what is their
// family's or their own.
func (h *Handler) Owned(api huma.API) {
	huma.Get(api, "/food/recipes", h.listRecipes)
	huma.Post(api, "/food/recipes", h.addRecipe, created)
	huma.Get(api, "/food/recipes/{id}", h.getRecipe)
	huma.Put(api, "/food/recipes/{id}", h.changeRecipe, noContent)
	huma.Delete(api, "/food/recipes/{id}", h.removeRecipe, noContent)

	h.planRoutes(api)
	h.shoppingRoutes(api)
}

func (h *Handler) planRoutes(api huma.API) {
	const plan = "/food/plans/{id}"
	huma.Get(api, "/food/plans", h.listPlans)
	huma.Put(api, plan+"/name", h.renamePlan, noContent)
	huma.Get(api, plan+"/meals", h.listMeals)
	huma.Post(api, plan+"/meals", h.addMeal, noContent)
	huma.Put(api, plan+"/meals/{meal}", h.changeMeal, noContent)
	huma.Delete(api, plan+"/meals/{meal}", h.removeMeal, noContent)
	huma.Put(api, plan+"/meals/{meal}/moment", h.moveMeal, noContent)
	huma.Get(api, plan+"/suggestions", h.suggest)
	huma.Get(api, plan+"/ingredients", h.listIngredients)
	huma.Get(api, plan+"/ingredient-groups", h.listGroups)
}

func (h *Handler) shoppingRoutes(api huma.API) {
	huma.Get(api, "/food/shopping", h.listShopping)
	huma.Post(api, "/food/shopping", h.addShopping, created)
	huma.Put(api, "/food/shopping/{id}", h.changeShopping)
	huma.Delete(api, "/food/shopping/{id}", h.removeShopping, noContent)

	huma.Get(api, "/food/categories", h.listCategories)
	huma.Post(api, "/food/categories", h.addCategory, created)
	huma.Put(api, "/food/categories/{id}", h.renameCategory)
	huma.Delete(api, "/food/categories/{id}", h.removeCategory, noContent)

	// The name of an item is in the body: it may hold a slash.
	huma.Get(api, "/food/item-names", h.listNames)
	huma.Put(api, "/food/item-names/category", h.setNameCategory, noContent)
	huma.Put(api, "/food/item-names/excluded", h.setNameExcluded, noContent)
	huma.Put(api, "/food/item-names/merged", h.mergeName, noContent)
	huma.Get(api, "/food/ingredient-units", h.listUnits)

	huma.Get(api, "/food/stores", h.listStores)
	huma.Post(api, "/food/stores", h.addStore, created)
	huma.Put(api, "/food/stores/{id}", h.renameStore)
	huma.Delete(api, "/food/stores/{id}", h.removeStore, noContent)
	huma.Get(api, "/food/stores/{id}/categories", h.listAisles)
	huma.Put(api, "/food/stores/{id}/categories", h.setAisles, noContent)
}

type answer[T any] struct{ Body T }

type answers[T any] struct {
	Body []T `nullable:"false"`
}

func created(op *huma.Operation)   { op.DefaultStatus = http.StatusCreated }
func noContent(op *huma.Operation) { op.DefaultStatus = http.StatusNoContent }

// visitor is who sent the request; the gate lets nobody through without.
func visitor(ctx context.Context) string {
	return contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey).ID
}

// failed answers with what went wrong. What belongs to another family is not
// found, like what doesn't exist.
func (h *Handler) failed(ctx context.Context, err error) error {
	var own *app.HTTPError
	if !errors.As(err, &own) {
		return h.errors.Answer(ctx, err)
	}
	if own.Status == http.StatusForbidden {
		return huma.NewError(http.StatusNotFound, "not found")
	}
	return huma.NewError(http.StatusUnprocessableEntity, own.Message)
}

// done answers a change that has nothing to tell.
func (h *Handler) done(ctx context.Context, err error) (*struct{}, error) {
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return nil, nil //nolint:nilnil // no content
}

// one answers with what a service returned, converted for the web.
func one[In, Out any](
	ctx context.Context, h *Handler, in In, err error, convert func(In) Out,
) (*answer[Out], error) {
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answer[Out]{Body: convert(in)}, nil
}

// many is one for a list.
func many[In, Out any](
	ctx context.Context, h *Handler, in []In, err error, convert func(In) Out,
) (*answers[Out], error) {
	if err != nil {
		return nil, h.failed(ctx, err)
	}
	return &answers[Out]{Body: listOf(in, convert)}, nil
}

// Path is the address of a recipe, a plan or anything else with an ID.
type Path struct {
	ID string `path:"id"`
}

func (p Path) id() uuid.UUID { return idOf(p.ID) }

// idOf reads an ID. One that is none finds nothing, like any other unknown ID.
func idOf(raw string) uuid.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil
	}
	return id
}

// listOf converts a list; an empty one becomes [], not null.
func listOf[In, Out any](in []In, convert func(In) Out) []Out {
	out := make([]Out, len(in))
	for i, item := range in {
		out[i] = convert(item)
	}
	return out
}
