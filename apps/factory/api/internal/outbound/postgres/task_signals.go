package postgres

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
	"tools.xdoubleu.com/apps/factory/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// observeSignals records the source events named in texts, keeping them open. A
// signal already recorded stays as it is, so a later close is not undone by a
// re-seen mention.
func (r *TasksRepository) observeSignals(
	ctx context.Context,
	taskID uuid.UUID,
	texts ...string,
) error {
	seen := map[string]bool{}
	for _, text := range texts {
		for _, ref := range domain.ParseSourceRefs(text) {
			key := ref.Source + "\x00" + ref.ExternalID
			if seen[key] {
				continue
			}
			seen[key] = true
			err := sqlc.New(r.db).ObserveSignal(ctx, sqlc.ObserveSignalParams{
				TaskID:     taskID,
				Source:     ref.Source,
				ExternalID: ref.ExternalID,
				Url:        ref.URL,
			})
			if err != nil {
				return postgres.PgxErrorToHTTPError(err)
			}
		}
	}
	return nil
}
