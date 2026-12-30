package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/postgres/sqlc"
)

// SetItemAlias exports alias as canonical, both already normalized. A
// canonical that is itself an alias resolves to its own canonical, and
// aliases of alias move along, so chains stay one level deep. The merge is of the
// first of people, instead of any other of them for the same name.
func (r *ShoppingRepository) SetItemAlias(
	ctx context.Context,
	people []string,
	alias, canonical string,
) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		canonical, err = q.ResolveAliasCanonical(
			ctx, sqlc.ResolveAliasCanonicalParams{
				People: people, Canonical: canonical,
			},
		)
		if err != nil {
			return err
		}
		if canonical == alias {
			return domain.ErrSelfAlias
		}

		if err = q.UpdateAliasesCanonical(
			ctx, sqlc.UpdateAliasesCanonicalParams{
				People: people, Alias: alias, Canonical: canonical,
			},
		); err != nil {
			return err
		}

		if err = q.DeleteAliases(ctx, sqlc.DeleteAliasesParams{
			People: people, Alias: alias,
		}); err != nil {
			return err
		}

		owner := people[0]
		return q.InsertAlias(ctx, sqlc.InsertAliasParams{
			OwnerUserID: &owner, Alias: alias, Canonical: canonical,
		})
	})
}

// DeleteItemAlias unmerges alias (normalized).
func (r *ShoppingRepository) DeleteItemAlias(
	ctx context.Context,
	people []string,
	alias string,
) error {
	return sqlc.New(r.db).DeleteAliases(ctx, sqlc.DeleteAliasesParams{
		People: people, Alias: alias,
	})
}

// ListIngredientUnits returns, per alias-resolved ingredient name and unit,
// the recipes of people using that pair.
func (r *ShoppingRepository) ListIngredientUnits(
	ctx context.Context,
	people []string,
) ([]domain.IngredientUnit, error) {
	rows, err := sqlc.New(r.db).ListIngredientUnits(ctx, people)
	if err != nil {
		return nil, err
	}
	result := make([]domain.IngredientUnit, 0, len(rows))
	for _, row := range rows {
		result = append(result, domain.IngredientUnit{
			Name: row.Name, Unit: row.Unit, RecipeIDs: row.RecipeIds,
		})
	}
	return result, nil
}
