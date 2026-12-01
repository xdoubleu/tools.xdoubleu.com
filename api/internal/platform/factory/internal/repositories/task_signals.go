package repositories

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/factory/internal/models"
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
		for _, ref := range models.ParseSourceRefs(text) {
			key := ref.Source + "\x00" + ref.ExternalID
			if seen[key] {
				continue
			}
			seen[key] = true
			_, err := r.db.Exec(ctx, `
				INSERT INTO factory.task_signals (task_id, source, external_id, url)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (task_id, source, external_id) DO UPDATE SET
					url = excluded.url,
					updated_at = now()
				WHERE excluded.url <> ''
					AND factory.task_signals.url IS DISTINCT FROM excluded.url`,
				taskID, ref.Source, ref.ExternalID, ref.URL)
			if err != nil {
				return postgres.PgxErrorToHTTPError(err)
			}
		}
	}
	return nil
}
