package services

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

type fakeSeriesStore struct {
	games []domain.SeriesGame
	err   error
}

func (f fakeSeriesStore) GetSeriesGames(
	context.Context,
	string,
) ([]domain.SeriesGame, error) {
	return f.games, f.err
}

func seriesGame(
	id int, name, qid, label, pos string, playtime int, rate string,
) domain.SeriesGame {
	//nolint:exhaustruct // only what the grouping reads
	return domain.SeriesGame{
		Game: domain.Game{
			ID: id, Name: name, Playtime: playtime, CompletionRate: rate,
		},
		SeriesQID:   qid,
		SeriesLabel: label,
		Position:    pos,
	}
}

func TestGetSeries(t *testing.T) {
	svc := NewSeriesService(fakeSeriesStore{err: nil, games: []domain.SeriesGame{
		seriesGame(1, "Solo", "Q9", "Solo Saga", "", 0, "0.00"),
		seriesGame(2, "B2", "Q1", "Alpha", "10", 120, "100.00"),
		seriesGame(3, "B1", "Q1", "Alpha", "2", 60, "50.00"),
		seriesGame(4, "Zed", "Q1", "Alpha", "", 0, "oops"),
		seriesGame(5, "Aaa", "Q1", "Alpha", "", 0, "0.00"),
	}})

	got, err := svc.GetSeries(t.Context(), "u")
	require.NoError(t, err)
	require.Len(t, got, 2)

	alpha := got[0]
	assert.Equal(t, "Alpha", alpha.Name)
	ids := []int{}
	for _, g := range alpha.Games {
		ids = append(ids, g.ID)
	}
	assert.Equal(t, []int{3, 2, 5, 4}, ids, "numeric positions, then unknown by name")
	assert.Equal(t, 2, alpha.PlayedCount)
	assert.Equal(t, 1, alpha.CompletedCount)
	assert.Equal(t, "37.50", alpha.CompletionRate)
	assert.Equal(t, "Solo Saga", got[1].Name)
}

func TestGetSeriesTieBreaksByName(t *testing.T) {
	got := groupSeries([]domain.SeriesGame{
		seriesGame(1, "x", "Q2", "beta", "1", 0, "0.00"),
		seriesGame(2, "y", "Q1", "Alpha", "1", 0, "0.00"),
	})
	assert.Equal(t, "Alpha", got[0].Name)
}

func TestGetSeriesStoreError(t *testing.T) {
	boom := errors.New("boom")
	svc := NewSeriesService(fakeSeriesStore{games: nil, err: boom})
	_, err := svc.GetSeries(t.Context(), "u")
	require.ErrorIs(t, err, boom)
}
