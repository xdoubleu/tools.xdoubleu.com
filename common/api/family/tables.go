package family

import (
	"context"
	_ "embed"

	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//go:embed tables.sql
var tables string

// CreateTables makes the family tables a Repository reads, if they aren't there
// yet.
func CreateTables(ctx context.Context, db postgres.DB) error {
	_, err := db.Exec(ctx, tables)
	return err
}
