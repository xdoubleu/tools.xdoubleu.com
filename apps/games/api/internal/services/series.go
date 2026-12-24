package services

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

// SeriesService groups a user's owned games by Wikidata series.
type SeriesService struct {
	store SeriesStore
}

func NewSeriesService(store SeriesStore) *SeriesService {
	return &SeriesService{store: store}
}

// GetSeries returns the user's series, those with the most games first, each
// ordered by position.
func (s *SeriesService) GetSeries(
	ctx context.Context,
	userID string,
) ([]domain.Series, error) {
	games, err := s.store.GetSeriesGames(ctx, userID)
	if err != nil {
		return nil, err
	}
	return groupSeries(games), nil
}

func groupSeries(games []domain.SeriesGame) []domain.Series {
	bySeries := map[string]*domain.Series{}
	order := []string{}
	for _, g := range games {
		series, ok := bySeries[g.SeriesQID]
		if !ok {
			//nolint:exhaustruct // totals are filled by finishSeries
			series = &domain.Series{QID: g.SeriesQID, Name: g.SeriesLabel}
			bySeries[g.SeriesQID] = series
			order = append(order, g.SeriesQID)
		}
		series.Games = append(series.Games, g)
	}

	result := make([]domain.Series, 0, len(order))
	for _, qid := range order {
		series := bySeries[qid]
		sortSeriesGames(series.Games)
		finishSeries(series)
		result = append(result, *series)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if len(result[i].Games) != len(result[j].Games) {
			return len(result[i].Games) > len(result[j].Games)
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}

// sortSeriesGames orders by numeric position, unknown positions last, then name.
func sortSeriesGames(games []domain.SeriesGame) {
	sort.SliceStable(games, func(i, j int) bool {
		pi, oki := parsePosition(games[i].Position)
		pj, okj := parsePosition(games[j].Position)
		if oki != okj {
			return oki
		}
		if oki && pi != pj {
			return pi < pj
		}
		return strings.ToLower(games[i].Name) < strings.ToLower(games[j].Name)
	})
}

func parsePosition(p string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
	return v, err == nil
}

func finishSeries(series *domain.Series) {
	sum := 0.0
	for _, g := range series.Games {
		if g.Playtime > 0 {
			series.PlayedCount++
		}
		rate, err := strconv.ParseFloat(g.CompletionRate, 64)
		if err != nil {
			rate = 0
		}
		if rate >= fullCompletion {
			series.CompletedCount++
		}
		sum += rate
	}
	series.CompletionRate = domain.CalculateAvgCompletionRate(
		sum/fullCompletion, len(series.Games),
	)
}
