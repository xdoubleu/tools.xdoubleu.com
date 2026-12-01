package services

import (
	"context"
	"errors"
	"math"
	"sort"
	"strconv"
	"time"

	"tools.xdoubleu.com/apps/games/internal/models"
	"tools.xdoubleu.com/apps/internal/progresshistory"
	"tools.xdoubleu.com/internal/kit/database"
)

var ErrInvalidBucket = errors.New("invalid bucket index")

type ProgressService struct {
	history  *progresshistory.Service
	progress ProgressStore
	steam    *SteamService
}

func NewProgressService(
	progress ProgressStore,
	steam *SteamService,
) *ProgressService {
	return &ProgressService{
		history:  progresshistory.NewService(progress),
		progress: progress,
		steam:    steam,
	}
}

func (s *ProgressService) Save(
	ctx context.Context,
	userID string,
	dates []string,
	values []string,
) error {
	return s.history.Save(ctx, userID, dates, values)
}

func (s *ProgressService) GetByDates(
	ctx context.Context,
	userID string,
	dateStart time.Time,
	dateEnd time.Time,
) ([]string, []string, error) {
	return s.history.GetByDates(ctx, userID, dateStart, dateEnd)
}

func (s *ProgressService) GetCurrentSteamCompletionRate(
	ctx context.Context,
	userID string,
) (string, error) {
	value, err := s.progress.GetLatest(ctx, userID)
	if err != nil {
		if errors.Is(err, database.ErrResourceNotFound) {
			return zeroRate, nil
		}
		return "", err
	}
	return value, nil
}

// GetCompletionRateDistribution buckets the averaged games, so the chart
// matches the headline rate (docs/adr-0018-completion-average-population.md).
// mode keeps only games whose co-op flag agrees with the filter.
func (s *ProgressService) GetCompletionRateDistribution(
	ctx context.Context,
	userID string,
	mode models.PlayMode,
) ([]int, [][]models.Game, error) {
	games, err := s.steam.GetAveragedGames(ctx, userID, mode)
	if err != nil {
		return nil, nil, err
	}

	counts, bucketGames := bucketCompletionRates(games)
	return counts, bucketGames, nil
}

// distributionBuckets: [0-9], [10-19], ..., [90-99], [100].
const distributionBuckets = 11

// bucketCompletionRates buckets games by completion rate, each bucket ordered
// by rate then name.
func bucketCompletionRates(games []models.Game) ([]int, [][]models.Game) {
	const maxCompletionRate = 100.0
	counts := make([]int, distributionBuckets)
	bucketGames := make([][]models.Game, distributionBuckets)
	for i := range bucketGames {
		bucketGames[i] = []models.Game{}
	}

	for _, game := range games {
		rate, parseErr := strconv.ParseFloat(game.CompletionRate, 64)
		if parseErr != nil || rate <= 0 {
			continue
		}

		var bucket int
		if rate >= maxCompletionRate {
			bucket = distributionBuckets - 1 // last bucket
		} else {
			bucket = int(math.Floor(rate / (distributionBuckets - 1)))
		}
		counts[bucket]++
		bucketGames[bucket] = append(bucketGames[bucket], game)
	}

	for i := range bucketGames {
		sort.Slice(bucketGames[i], func(a, b int) bool {
			rateA, _ := strconv.ParseFloat(bucketGames[i][a].CompletionRate, 64)
			rateB, _ := strconv.ParseFloat(bucketGames[i][b].CompletionRate, 64)
			if rateA != rateB {
				return rateA < rateB
			}
			return bucketGames[i][a].Name < bucketGames[i][b].Name
		})
	}

	return counts, bucketGames
}

func DistributionLabels() []string {
	return []string{
		"0–9%",
		"10–19%",
		"20–29%",
		"30–39%",
		"40–49%",
		"50–59%",
		"60–69%",
		"70–79%",
		"80–89%",
		"90–99%",
		"100%",
	}
}

func (s *ProgressService) GetDistributionBucket(
	ctx context.Context,
	userID string,
	bucket int,
	mode models.PlayMode,
) (string, []models.Game, error) {
	labels := DistributionLabels()
	if bucket < 0 || bucket >= len(labels) {
		return "", nil, ErrInvalidBucket
	}

	_, bucketGames, err := s.GetCompletionRateDistribution(ctx, userID, mode)
	if err != nil {
		return "", nil, err
	}

	return labels[bucket], bucketGames[bucket], nil
}
