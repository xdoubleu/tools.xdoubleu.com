package movies_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
)

func TestListBacklog(t *testing.T) {
	const uid = "movies-backlog-test-user"
	c := newClient(t, uid, fakeTMDB{})
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = testDB.Exec(ctx, "DELETE FROM movies.user_titles WHERE user_id = $1", uid)
		_, _ = testDB.Exec(ctx, `
			DELETE FROM movies.titles t WHERE NOT EXISTS (
				SELECT 1 FROM movies.user_titles ut WHERE ut.title_id = t.id)`)
	})
	add(t, c, "movie", 603, "watched")
	add(t, c, "movie", 129, "want")
	add(t, c, "series", 1396, "want")

	items, err := newApp(uid, fakeTMDB{}).ListBacklog(context.Background(), uid)
	require.NoError(t, err)

	require.Len(t, items, 2)
	got := map[string]consumption.BacklogItem{}
	for _, i := range items {
		got[i.ItemID] = i
	}
	assert.Equal(t, consumption.DomainMovies, got["movie:129"].Domain)
	assert.Equal(t, consumption.DomainSeries, got["series:1396"].Domain)
	assert.Equal(t, "movies", got["movie:129"].App)
	assert.False(t, got["movie:129"].AddedAt.IsZero())
}

func TestListBacklog_Error(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := newApp(userID, fakeTMDB{}).ListBacklog(ctx, userID)
	assert.Error(t, err)
}
