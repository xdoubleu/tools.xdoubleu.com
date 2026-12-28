package jobs

import (
	"context"
	"log/slog"
	"time"
)

// SteamJobID identifies the Steam sync job, which users can force-run.
const SteamJobID = "steam"

// steamPlayers is the slice of services.IntegrationsService SteamJob needs.
type steamPlayers interface {
	SteamPlayers(ctx context.Context) ([]string, error)
}

// steamSyncer is the slice of services.SteamService SteamJob needs.
type steamSyncer interface {
	SyncUser(ctx context.Context, userID string) error
}

type SteamJob struct {
	players      steamPlayers
	steamService steamSyncer
}

func NewSteamJob(
	players steamPlayers,
	steamService steamSyncer,
) SteamJob {
	return SteamJob{
		players:      players,
		steamService: steamService,
	}
}

func (j SteamJob) ID() string {
	return SteamJobID
}

func (j SteamJob) RunEvery() time.Duration {
	const hoursInDay = 24
	return hoursInDay * time.Hour
}

func (j SteamJob) Run(ctx context.Context, logger *slog.Logger) error {
	userIDs, err := j.players.SteamPlayers(ctx)
	if err != nil {
		return err
	}

	// A per-user failure only skips that user (and is logged to Sentry);
	// failing the job would stop its last-success time from advancing.
	for _, userID := range userIDs {
		if userErr := j.runForUser(ctx, logger, userID); userErr != nil {
			logger.ErrorContext(ctx, "steam job failed for user",
				slog.String("userID", userID),
				slog.Any("error", userErr),
			)
		}
	}

	return nil
}

func (j SteamJob) runForUser(
	ctx context.Context,
	logger *slog.Logger,
	userID string,
) error {
	logger.DebugContext(ctx, "syncing steam data", slog.String("userID", userID))
	return j.steamService.SyncUser(ctx, userID)
}
