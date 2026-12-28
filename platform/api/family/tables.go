package family

import (
	"context"
	_ "embed"

	"tools.xdoubleu.com/kit/api/database/postgres"
)

//go:embed tables.sql
var tables string

// CreateTables makes the family tables a Repository reads, if they aren't there
// yet. The old server's own come from cmd/api/migrations.
func CreateTables(ctx context.Context, db postgres.DB) error {
	_, err := db.Exec(ctx, tables)
	return err
}
