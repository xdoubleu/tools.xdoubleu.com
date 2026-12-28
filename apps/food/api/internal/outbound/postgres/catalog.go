package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/food/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
)

// ListItemNames returns distinct normalized names from the custom
// items of people, recipe ingredients and meal-plan custom entries, with an
// excluded flag. A name is excluded only when no active source remains, so
// the UI can offer to restore it. Canonicals of active aliases count as
// active, since they're what the export shows.
func (r *ShoppingRepository) ListItemNames(
	ctx context.Context,
	people []string,
) ([]domain.ItemName, error) {
	rows, err := r.db.Query(ctx, `
		WITH aliases AS (`+aliasesOf("$1")+`),
		sources AS (
		    SELECT DISTINCT LOWER(TRIM(name)) AS name
		    FROM shoppinglist.custom_items
		    WHERE owner_user_id = ANY($1) AND TRIM(name) != ''
		    UNION
		    SELECT DISTINCT LOWER(TRIM(i.name)) AS name
		    FROM recipes.ingredients i
		    JOIN recipes.recipes r ON r.id = i.recipe_id
		    WHERE r.user_id = ANY($1) AND TRIM(i.name) != ''
		    UNION
		    -- Recipe-less meal entries store hand-typed items as a
		    -- newline-separated list in custom_name (each line a bare "name" or
		    -- "name\tamount"); surface those names so they can be merged.
		    SELECT DISTINCT LOWER(TRIM(split_part(item, E'\t', 1))) AS name
		    FROM mealplans.plan_meals pm
		    JOIN mealplans.plans p ON p.id = pm.plan_id
		        AND p.owner_user_id = ANY($1),
		         unnest(string_to_array(pm.custom_name, E'\n')) AS item
		    WHERE pm.recipe_id IS NULL
		      AND pm.exclude_from_shopping_list = FALSE
		      AND TRIM(split_part(item, E'\t', 1)) != ''
		),
		active AS (
		    SELECT name FROM sources
		    UNION
		    SELECT a.canonical
		    FROM aliases a
		    JOIN sources s ON s.name = a.alias
		),
		excluded AS (
		    -- Names that currently only exist on excluded meal-plan entries.
		    SELECT DISTINCT LOWER(TRIM(split_part(item, E'\t', 1))) AS name
		    FROM mealplans.plan_meals pm
		    JOIN mealplans.plans p ON p.id = pm.plan_id
		        AND p.owner_user_id = ANY($1),
		         unnest(string_to_array(pm.custom_name, E'\n')) AS item
		    WHERE pm.recipe_id IS NULL
		      AND pm.exclude_from_shopping_list = TRUE
		      AND TRIM(split_part(item, E'\t', 1)) != ''
		),
		names AS (
		    SELECT name, FALSE AS excluded FROM active
		    UNION ALL
		    SELECT name, TRUE AS excluded FROM excluded
		    WHERE name NOT IN (SELECT name FROM active)
		)
		SELECT
		    n.name,
		    n.excluded,
		    COALESCE(a.canonical, '')
		FROM names n
		LEFT JOIN aliases a ON a.alias = n.name
		ORDER BY n.name`,
		people,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.ItemName
	for rows.Next() {
		var n domain.ItemName
		if err = rows.Scan(
			&n.Name, &n.Excluded, &n.MergedInto,
		); err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, rows.Err()
}

// ListItemCategories returns the raw name -> category map for a family.
func (r *ShoppingRepository) ListItemCategories(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.ItemCategory, error) {
	rows, err := r.db.Query(ctx, `
		SELECT name, category_id::text
		FROM shoppinglist.item_categories
		WHERE family_id = $1
		ORDER BY name`,
		familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.ItemCategory
	for rows.Next() {
		var ic domain.ItemCategory
		if err = rows.Scan(&ic.Name, &ic.CategoryID); err != nil {
			return nil, err
		}
		result = append(result, ic)
	}
	return result, rows.Err()
}

// SetItemCategory assigns categoryID to name; uuid.Nil removes the mapping.
func (r *ShoppingRepository) SetItemCategory(
	ctx context.Context,
	familyID uuid.UUID,
	name string,
	categoryID uuid.UUID,
) error {
	if categoryID == uuid.Nil {
		_, err := r.db.Exec(ctx, `
			DELETE FROM shoppinglist.item_categories
			WHERE family_id = $1 AND name = LOWER(TRIM($2))`,
			familyID, name,
		)
		return err
	}

	result, err := r.db.Exec(ctx, `
		INSERT INTO shoppinglist.item_categories (family_id, name, category_id)
		SELECT $1, LOWER(TRIM($2)), c.id
		FROM shoppinglist.categories c
		WHERE c.id = $3 AND c.family_id = $1
		ON CONFLICT (family_id, name)
		DO UPDATE SET category_id = excluded.category_id`,
		familyID, name, categoryID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// SetItemExcluded removes a name and its aliases from the export (flagging
// matching meal-plan entries and deleting matching custom items) or restores
// them (clearing the flag only). Recipe ingredients are never touched.
func (r *ShoppingRepository) SetItemExcluded(
	ctx context.Context,
	people []string,
	name string,
	excluded bool,
) error {
	_, err := r.db.Exec(ctx, itemWithAliasesCTE+`
		UPDATE mealplans.plan_meals pm
		SET exclude_from_shopping_list = $3
		FROM mealplans.plans p
		WHERE pm.plan_id = p.id
		  AND pm.recipe_id IS NULL
		  AND p.owner_user_id = ANY($1)
		  AND EXISTS (
		      SELECT 1
		      FROM unnest(string_to_array(pm.custom_name, E'\n')) AS item
		      WHERE LOWER(TRIM(split_part(item, E'\t', 1)))
		          IN (SELECT name FROM names)
		  )`,
		people, name, excluded,
	)
	if err != nil {
		return err
	}

	if !excluded {
		return nil
	}

	_, err = r.db.Exec(ctx, itemWithAliasesCTE+`
		DELETE FROM shoppinglist.custom_items
		WHERE owner_user_id = ANY($1)
		  AND LOWER(TRIM(name)) IN (SELECT name FROM names)`,
		people, name,
	)
	return err
}

// itemWithAliasesCTE binds names to $2 (normalized) and its aliases among
// people $1.
const itemWithAliasesCTE = `
	WITH names AS (
	    SELECT LOWER(TRIM($2)) AS name
	    UNION
	    SELECT alias FROM shoppinglist.item_aliases
	    WHERE owner_user_id = ANY($1) AND canonical = LOWER(TRIM($2))
	)`
