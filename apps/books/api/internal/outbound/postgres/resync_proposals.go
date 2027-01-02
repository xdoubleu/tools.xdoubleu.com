package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// ReplaceResyncProposals atomically replaces the whole table, so books no
// longer flagged drop out.
func (repo *BooksRepository) ReplaceResyncProposals(
	ctx context.Context,
	entries map[uuid.UUID][]byte,
) error {
	//nolint:exhaustruct //default tx options
	tx, err := repo.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := sqlc.New(tx)
	if err = q.DeleteAllResyncProposals(ctx); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}

	for bookID, raw := range entries {
		err = q.InsertResyncProposal(ctx, sqlc.InsertResyncProposalParams{
			BookID: bookID, Proposals: raw,
		})
		if err != nil {
			return postgres.PgxErrorToHTTPError(err)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	return nil
}

// ListResyncProposals returns every stored proposal with its book, by title.
func (repo *BooksRepository) ListResyncProposals(
	ctx context.Context,
) ([]domain.ResyncProposalRow, error) {
	rows, err := sqlc.New(repo.db).ListResyncProposals(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}

	var out []domain.ResyncProposalRow
	for _, row := range rows {
		out = append(out, domain.ResyncProposalRow{
			Book:          *bookFromModel(row.BooksBook),
			ProposalsJSON: row.Proposals,
		})
	}
	return out, nil
}

// GetResyncProposal returns one book's proposal, or ErrResourceNotFound.
func (repo *BooksRepository) GetResyncProposal(
	ctx context.Context,
	bookID uuid.UUID,
) (*domain.ResyncProposalRow, error) {
	row, err := sqlc.New(repo.db).GetResyncProposal(ctx, bookID)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &domain.ResyncProposalRow{
		Book:          *bookFromModel(row.BooksBook),
		ProposalsJSON: row.Proposals,
	}, nil
}

// countToInt narrows a count query result that fits comfortably in an int.
func countToInt(v int64) int {
	return int(v)
}

// GetSourceStats computes SourceStats in a single aggregate query.
func (repo *BooksRepository) GetSourceStats(
	ctx context.Context,
) (*domain.SourceStats, error) {
	row, err := sqlc.New(repo.db).GetSourceStats(ctx)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return &domain.SourceStats{
		TotalBooks:       countToInt(row.TotalBooks),
		UniCatFound:      countToInt(row.UnicatFound),
		HardcoverFound:   countToInt(row.HardcoverFound),
		UniCatMissed:     countToInt(row.UnicatMissed),
		HardcoverMissed:  countToInt(row.HardcoverMissed),
		UniCatUnique:     countToInt(row.UnicatUnique),
		HardcoverUnique:  countToInt(row.HardcoverUnique),
		Both:             countToInt(row.BothFound),
		BothMissed:       countToInt(row.BothMissed),
		NotFoundAnywhere: countToInt(row.NotFoundAnywhere),
		NeverScanned:     countToInt(row.NeverScanned),
	}, nil
}

// DeleteResyncProposal removes one book's proposal; a no-op if none exists.
func (repo *BooksRepository) DeleteResyncProposal(
	ctx context.Context,
	bookID uuid.UUID,
) error {
	err := sqlc.New(repo.db).DeleteResyncProposal(ctx, bookID)
	return postgres.PgxErrorToHTTPError(err)
}
