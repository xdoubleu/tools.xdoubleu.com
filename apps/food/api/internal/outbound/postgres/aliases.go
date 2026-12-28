package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
)

// aliasesOf selects what each name is bought as, by the merges of the people in
// parameter people. Where two of them merged the same name, the first one's counts.
func aliasesOf(people string) string {
	return `
		SELECT DISTINCT ON (alias) alias, canonical
		FROM shoppinglist.item_aliases
		WHERE owner_user_id = ANY(` + people + `)
		ORDER BY alias, array_position(` + people + `, owner_user_id)`
}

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
		err := tx.QueryRow(ctx, `
			WITH aliases AS (`+aliasesOf("$1")+`)
			SELECT COALESCE(
			    (SELECT canonical FROM aliases WHERE alias = $2), $2
			)`,
			people, canonical,
		).Scan(&canonical)
		if err != nil {
			return err
		}
		if canonical == alias {
			return domain.ErrSelfAlias
		}

		if _, err = tx.Exec(ctx, `
			UPDATE shoppinglist.item_aliases
			SET canonical = $3
			WHERE owner_user_id = ANY($1) AND canonical = $2`,
			people, alias, canonical,
		); err != nil {
			return err
		}

		if _, err = tx.Exec(ctx, `
			DELETE FROM shoppinglist.item_aliases
			WHERE owner_user_id = ANY($1) AND alias = $2`,
			people, alias,
		); err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO shoppinglist.item_aliases (owner_user_id, alias, canonical)
			VALUES ($1, $2, $3)`,
			people[0], alias, canonical,
		)
		return err
	})
}

// DeleteItemAlias unmerges alias (normalized).
func (r *ShoppingRepository) DeleteItemAlias(
	ctx context.Context,
	people []string,
	alias string,
) error {
	_, err := r.db.Exec(ctx, `
		DELETE FROM shoppinglist.item_aliases
		WHERE owner_user_id = ANY($1) AND alias = $2`,
		people, alias,
	)
	return err
}

// ListIngredientUnits returns, per alias-resolved ingredient name and unit,
// the recipes of people using that pair.
func (r *ShoppingRepository) ListIngredientUnits(
	ctx context.Context,
	people []string,
) ([]domain.IngredientUnit, error) {
	rows, err := r.db.Query(ctx, `
		WITH aliases AS (`+aliasesOf("$1")+`)
		SELECT
		    COALESCE(a.canonical, LOWER(TRIM(i.name))) AS name,
		    TRIM(i.unit) AS unit,
		    array_agg(DISTINCT r.id::text ORDER BY r.id::text) AS recipe_ids
		FROM recipes.ingredients i
		JOIN recipes.recipes r ON r.id = i.recipe_id
		LEFT JOIN aliases a ON a.alias = LOWER(TRIM(i.name))
		WHERE r.user_id = ANY($1) AND TRIM(i.name) != ''
		GROUP BY COALESCE(a.canonical, LOWER(TRIM(i.name))), TRIM(i.unit)
		ORDER BY 1, 2`,
		people,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.IngredientUnit
	for rows.Next() {
		var u domain.IngredientUnit
		if err = rows.Scan(&u.Name, &u.Unit, &u.RecipeIDs); err != nil {
			return nil, err
		}
		result = append(result, u)
	}
	return result, rows.Err()
}
