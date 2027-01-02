package postgres

import (
	"context"
	"time"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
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
	rows, err := sqlc.New(repo.db).ListProgressByDates(
		ctx,
		sqlc.ListProgressByDatesParams{
			UserID: userID, DateStart: dateStart, DateEnd: dateEnd,
		},
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	records := make([]progresshistory.Record, 0, len(rows))
	for _, row := range rows {
		records = append(records, progresshistory.Record{
			Value: row.Value, Date: row.Date,
		})
	}
	return records, nil
}

func (repo *ProgressRepository) GetLastValueBefore(
	ctx context.Context,
	userID string,
	date time.Time,
) (string, error) {
	value, err := sqlc.New(repo.db).GetLastProgressBefore(
		ctx,
		sqlc.GetLastProgressBeforeParams{UserID: userID, Date: date},
	)
	if err != nil {
		return "", postgres.PgxErrorToHTTPError(err)
	}
	return value, nil
}

func (repo *ProgressRepository) Upsert(
	ctx context.Context,
	userID string,
	dates []string,
	values []string,
) error {
	q := sqlc.New(repo.db)
	for i := range dates {
		date, _ := time.Parse(domain.ProgressDateFormat, dates[i])
		err := q.UpsertProgress(ctx, sqlc.UpsertProgressParams{
			UserID: userID, Date: date, Value: values[i],
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}
	return nil
}
