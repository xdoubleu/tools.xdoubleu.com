package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// Channels are the rows of connections.channels.
type Channels struct{ db postgres.DB }

// NewChannels returns the channels in db.
func NewChannels(db postgres.DB) *Channels { return &Channels{db: db} }

// Chosen returns the channel of each topic that has one.
func (c *Channels) Chosen(ctx context.Context) (map[domain.Topic]string, error) {
	rows, err := c.db.Query(ctx, "SELECT topic, channel_id FROM connections.channels")
	if err != nil {
		return nil, err
	}
	chosen := make(map[domain.Topic]string)
	var topic, channel string
	_, err = pgx.ForEachRow(rows, []any{&topic, &channel}, func() error {
		chosen[domain.Topic(topic)] = channel
		return nil
	})
	return chosen, err
}

// Choose stores the channel of topic, in place of the one that was there.
func (c *Channels) Choose(
	ctx context.Context, topic domain.Topic, channel, by string,
) error {
	_, err := c.db.Exec(ctx, `
		INSERT INTO connections.channels (topic, channel_id, chosen_by)
		VALUES ($1, $2, $3)
		ON CONFLICT (topic) DO UPDATE SET
			channel_id = EXCLUDED.channel_id,
			chosen_by = EXCLUDED.chosen_by,
			chosen_at = now()
	`, topic, channel, by)
	return err
}
