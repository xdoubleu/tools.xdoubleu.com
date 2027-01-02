package services

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/domain"
)

type progressAccounts struct{ id string }

func (a progressAccounts) SteamID(context.Context, string) (string, error) {
	return a.id, nil
}

func (a progressAccounts) SteamPlayers(context.Context) ([]string, error) {
	return nil, nil
}

type progressStore struct {
	SteamStore
	saved int
}

func (s *progressStore) GetAllGames(context.Context, string) ([]domain.Game, error) {
	return nil, nil
}

func (s *progressStore) SaveLibrary(
	_ context.Context,
	_ string,
	games map[int]*domain.Game,
	_ map[int][]domain.Achievement,
	_, _ []string,
) error {
	s.saved = len(games)
	return nil
}

func progressClient(games int) stubSteamClient {
	return stubSteamClient{
		ownedGames: func(context.Context, string) (*OwnedGamesResponse, error) {
			all := make([]SteamGame, games)
			for i := range all {
				all[i] = SteamGame{
					AppID: i + 1, Name: "Game", HasCommunityVisibleStats: true,
					PlaytimeForever: 0, RtimeLastPlayed: 0,
				}
			}
			return &OwnedGamesResponse{
				Response: OwnedGamesResponseData{GameCount: games, Games: all},
			}, nil
		},
		archived: nil,
		playerAchievements: func(
			context.Context, string, int,
		) (*AchievementsResponse, error) {
			return &AchievementsResponse{
				PlayerStats: PlayerStats{
					Success: true, SteamID: "", GameName: "",
					Achievements: []SteamAchievement{{
						APIName: "A", Achieved: 1, UnlockTime: 1700000000,
						Name: "A", Description: "",
					}},
				},
			}, nil
		},
		schemaForGame: func(context.Context, int) (*GetSchemaForGameResponse, error) {
			return &GetSchemaForGameResponse{
				Game: GameSchema{
					GameName: "", GameVersion: "",
					AvailableGameStats: AvailableGameStats{
						Achievements: []AchievementSchema{{
							Name: "A", DefaultValue: 0, DisplayName: "A",
							Description: "", Hidden: 0, Icon: "", IconGray: "",
						}},
					},
				},
			}, nil
		},
		globalPercents: func(
			context.Context, int,
		) (*GlobalAchievementPercentagesResponse, error) {
			//nolint:exhaustruct // an empty map is enough
			return &GlobalAchievementPercentagesResponse{}, nil
		},
	}
}

func progressService(store *progressStore, client stubSteamClient) *SteamService {
	return &SteamService{
		logger:        discardLogger(),
		clientFactory: func(string) SteamClient { return client },
		steamAPIKey:   "key",
		steam:         store,
		accounts:      NewAccountsService(progressAccounts{id: "steam-id"}),
	}
}

func TestSyncUserProgressReportsGames(t *testing.T) {
	const games = 2
	store := &progressStore{SteamStore: nil, saved: 0}
	svc := progressService(store, progressClient(games))
	var reports [][2]int
	err := svc.SyncUserProgress(t.Context(), "user", func(processed, total int) {
		reports = append(reports, [2]int{processed, total})
	})
	require.NoError(t, err)
	require.Len(t, reports, 1+games)
	assert.Equal(t, [2]int{0, games}, reports[0])
	assert.Equal(t, [2]int{games, games}, reports[games])
	assert.Equal(t, games, store.saved)

	require.NoError(t, svc.SyncUser(t.Context(), "user"))
}
