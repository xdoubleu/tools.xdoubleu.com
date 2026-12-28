package jobqueue

import (
	"context"
	_ "embed"

	"tools.xdoubleu.com/kit/api/database/postgres"
)

//go:embed job_runs.sql
var jobRunsTable string

// CreateTable makes the table with every job's runs, if it isn't there yet.
func CreateTable(ctx context.Context, db postgres.DB) error {
	_, err := db.Exec(ctx, jobRunsTable)
	return err
}
