package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
	"tools.xdoubleu.com/apps/games/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
	"tools.xdoubleu.com/common/api/progresshistory"
)

type ProgressRepository struct {
	db postgres.DB
}

func (repo *ProgressRepository) GetByDates(
	ctx context.Context,
	userID string,
	dateStart time.Time,
	dateEnd time.Time,
) ([]progresshistory.Record, error) {
	rows, err := sqlc.New(repo.db).GetProgressByDates(
		ctx, sqlc.GetProgressByDatesParams{
			UserID: userID,
			Date:   pgtype.Date{Time: dateStart, Valid: true}, //nolint:exhaustruct //no infinity
			Date_2: pgtype.Date{Time: dateEnd, Valid: true},   //nolint:exhaustruct //no infinity
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	records := make([]progresshistory.Record, 0, len(rows))
	for _, row := range rows {
		records = append(records, progresshistory.Record{
			Value: row.Value,
			Date:  row.Date.Time,
		})
	}

	return records, nil
}

func (repo *ProgressRepository) GetLatest(
	ctx context.Context,
	userID string,
) (string, error) {
	value, err := sqlc.New(repo.db).GetLatestProgress(ctx, userID)
	if err != nil {
		return "", postgres.PgxErrorToHTTPError(err)
	}
	return value, nil
}

func (repo *ProgressRepository) GetLastValueBefore(
	ctx context.Context,
	userID string,
	date time.Time,
) (string, error) {
	value, err := sqlc.New(repo.db).GetLastProgressValueBefore(
		ctx, sqlc.GetLastProgressValueBeforeParams{
			UserID:  userID,
			Column2: pgtype.Date{Time: date, Valid: true}, //nolint:exhaustruct //no infinity
		},
	)
	if err != nil {
		return "", postgres.PgxErrorToHTTPError(err)
	}

	return value, nil
}

// UpsertTx writes progress rows on q (nil = the repository's connection).
func (repo *ProgressRepository) UpsertTx(
	ctx context.Context,
	q Querier,
	userID string,
	dates []string,
	values []string,
) error {
	if q == nil {
		q = repo.db
	}

	queries := sqlc.New(q)
	for i := range dates {
		date, _ := time.Parse(domain.ProgressDateFormat, dates[i])
		err := queries.UpsertProgress(ctx, sqlc.UpsertProgressParams{
			UserID: userID,
			Date:   pgtype.Date{Time: date, Valid: true}, //nolint:exhaustruct //no infinity
			Value:  values[i],
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}

	return nil
}

// Upsert satisfies the progresshistory storage interface (no transaction).
func (repo *ProgressRepository) Upsert(
	ctx context.Context,
	userID string,
	dates []string,
	values []string,
) error {
	return repo.UpsertTx(ctx, nil, userID, dates, values)
}
