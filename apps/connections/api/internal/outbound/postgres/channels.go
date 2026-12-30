package postgres

import (
	"context"

	"tools.xdoubleu.com/apps/connections/api/internal/domain"
	"tools.xdoubleu.com/apps/connections/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// Channels are the rows of connections.channels.
type Channels struct{ db postgres.DB }

// NewChannels returns the channels in db.
func NewChannels(db postgres.DB) *Channels { return &Channels{db: db} }

// Chosen returns the channel of each topic that has one.
func (c *Channels) Chosen(ctx context.Context) (map[domain.Topic]string, error) {
	rows, err := sqlc.New(c.db).ChosenChannels(ctx)
	if err != nil {
		return nil, err
	}
	chosen := make(map[domain.Topic]string, len(rows))
	for _, row := range rows {
		chosen[domain.Topic(row.Topic)] = row.ChannelID
	}
	return chosen, nil
}

// Choose stores the channel of topic, in place of the one that was there.
func (c *Channels) Choose(
	ctx context.Context, topic domain.Topic, channel, by string,
) error {
	return sqlc.New(c.db).ChooseChannel(ctx, sqlc.ChooseChannelParams{
		Topic:     string(topic),
		ChannelID: channel,
		ChosenBy:  by,
	})
}
