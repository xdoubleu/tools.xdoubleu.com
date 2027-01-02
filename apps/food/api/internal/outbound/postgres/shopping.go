package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type ShoppingRepository struct {
	db postgres.DB
}

func newShoppingRepository(db postgres.DB) *ShoppingRepository {
	return &ShoppingRepository{db: db}
}

// CheckPlanAccess returns an error if planID is of nobody among people.
func (r *ShoppingRepository) CheckPlanAccess(
	ctx context.Context,
	planID uuid.UUID,
	people []string,
) error {
	exists, err := sqlc.New(r.db).CheckPlanAccess(
		ctx, sqlc.CheckPlanAccessParams{PlanID: planID, People: people},
	)
	if err != nil {
		return err
	}
	if !exists {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *ShoppingRepository) GetCustomItems(
	ctx context.Context,
	people []string,
) ([]domain.ShoppingItem, error) {
	rows, err := sqlc.New(r.db).GetCustomItems(ctx, people)
	if err != nil {
		return nil, err
	}
	result := make([]domain.ShoppingItem, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.ShoppingItem{
			ID: row.CiID, Name: row.Name, Unit: row.Unit, Amount: row.CiAmount,
			RecipeName: "", GroupName: "",
		})
	}
	return result, nil
}

// AddCustomItem inserts an item for the first of people. With a valid id, a repeat
// returns the existing row without changing it; an id of anyone else is
// ErrResourceNotFound.
func (r *ShoppingRepository) AddCustomItem(
	ctx context.Context,
	people []string,
	id uuid.NullUUID,
	name, unit string,
	amount float64,
) (domain.ShoppingItem, error) {
	row, err := sqlc.New(r.db).AddCustomItem(ctx, sqlc.AddCustomItemParams{
		ID:          nullableUUID(id),
		OwnerUserID: people[0],
		Name:        name,
		Amount:      amount,
		Unit:        unit,
		People:      people,
	})
	if err != nil {
		return domain.ShoppingItem{}, postgres.PgxErrorToHTTPError(err)
	}
	return domain.ShoppingItem{
		ID: row.ID, Name: row.Name, Unit: row.Unit, Amount: row.Amount,
		RecipeName: "", GroupName: "",
	}, nil
}

func (r *ShoppingRepository) UpdateCustomItem(
	ctx context.Context,
	people []string,
	itemID uuid.UUID,
	name, unit string,
	amount float64,
) (domain.ShoppingItem, error) {
	row, err := sqlc.New(r.db).UpdateCustomItem(ctx, sqlc.UpdateCustomItemParams{
		ID: itemID, People: people, Name: name, Amount: amount, Unit: unit,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ShoppingItem{}, database.ErrResourceNotFound
	}
	if err != nil {
		return domain.ShoppingItem{}, err
	}
	return domain.ShoppingItem{
		ID: row.ID, Name: row.Name, Unit: row.Unit, Amount: row.Amount,
		RecipeName: "", GroupName: "",
	}, nil
}

func (r *ShoppingRepository) DeleteCustomItem(
	ctx context.Context,
	people []string,
	itemID uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteCustomItem(
		ctx, sqlc.DeleteCustomItemParams{ID: itemID, People: people},
	)
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

func (r *ShoppingRepository) GetMealPlanExportItems(
	ctx context.Context,
	planID uuid.UUID,
	people []string,
	start, end time.Time,
	pastSlots []string,
	excludedGroups []string,
) ([]domain.ShoppingItem, error) {
	// A nil slice would be sent as NULL, making ANY($n::text[]) exclude rows.
	if pastSlots == nil {
		pastSlots = []string{}
	}
	if excludedGroups == nil {
		excludedGroups = []string{}
	}
	rows, err := sqlc.New(r.db).GetMealPlanExportItems(
		ctx, sqlc.GetMealPlanExportItemsParams{
			PlanID:         planID,
			People:         people,
			Start:          start,
			End:            end,
			PastSlots:      pastSlots,
			ExcludedGroups: excludedGroups,
		},
	)
	if err != nil {
		return nil, err
	}
	result := make([]domain.ShoppingItem, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.ShoppingItem{
			RecipeName: row.RecipeName,
			GroupName:  row.GroupName,
			Name:       row.Name,
			Unit:       row.Unit,
			Amount:     row.TotalAmount,
			ID:         "",
		})
	}
	return result, nil
}

func (r *ShoppingRepository) GetPlanIngredientGroups(
	ctx context.Context,
	planID uuid.UUID,
	people []string,
	start, end time.Time,
	pastSlots []string,
) ([]domain.PlanIngredientGroup, error) {
	if pastSlots == nil {
		pastSlots = []string{}
	}
	rows, err := sqlc.New(r.db).GetPlanIngredientGroups(
		ctx, sqlc.GetPlanIngredientGroupsParams{
			PlanID:    planID,
			People:    people,
			Start:     start,
			End:       end,
			PastSlots: pastSlots,
		},
	)
	if err != nil {
		return nil, err
	}
	result := make([]domain.PlanIngredientGroup, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.PlanIngredientGroup{
			RecipeName: row.RecipeName, GroupName: row.GroupName,
		})
	}
	return result, nil
}
