package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/shoppinglist/api/internal/domain"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

func (r *ShoppingRepository) ListCategories(
	ctx context.Context,
	familyID uuid.UUID,
) ([]domain.Category, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, name
		FROM shoppinglist.categories
		WHERE family_id = $1
		ORDER BY name`,
		familyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.Category
	for rows.Next() {
		var c domain.Category
		if err = rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

// CreateCategory inserts a category; a valid id makes repeats idempotent
// like AddCustomItem.
func (r *ShoppingRepository) CreateCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.NullUUID,
	name string,
) (domain.Category, error) {
	var c domain.Category
	err := r.db.QueryRow(ctx, `
		INSERT INTO shoppinglist.categories (id, family_id, name)
		VALUES (COALESCE($3::uuid, gen_random_uuid()), $1, $2)
		ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id
			WHERE categories.family_id = EXCLUDED.family_id
		RETURNING id::text, name`,
		familyID, name, id,
	).Scan(&c.ID, &c.Name)
	if err != nil {
		return domain.Category{}, postgres.PgxErrorToHTTPError(err)
	}
	return c, nil
}

func (r *ShoppingRepository) RenameCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.UUID,
	name string,
) (domain.Category, error) {
	var c domain.Category
	err := r.db.QueryRow(ctx, `
		UPDATE shoppinglist.categories
		SET name = $3
		WHERE id = $1 AND family_id = $2
		RETURNING id::text, name`,
		id, familyID, name,
	).Scan(&c.ID, &c.Name)
	if err != nil {
		return domain.Category{}, postgres.PgxErrorToHTTPError(err)
	}
	return c, nil
}

func (r *ShoppingRepository) DeleteCategory(
	ctx context.Context,
	familyID uuid.UUID,
	id uuid.UUID,
) error {
	result, err := r.db.Exec(ctx, `
		DELETE FROM shoppinglist.categories
		WHERE id = $1 AND family_id = $2`,
		id, familyID,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}
