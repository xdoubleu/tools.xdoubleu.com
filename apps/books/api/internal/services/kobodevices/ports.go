package kobodevices

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
)

// DeviceStore is the Kobo device storage the service manages.
type DeviceStore interface {
	CreateKoboDevice(
		ctx context.Context,
		userID,
		name,
		serial,
		tokenHash string,
	) (domain.KoboDevice, error)
	DeleteKoboDevice(ctx context.Context, userID string, deviceID uuid.UUID) error
	GetKoboAuthByTokenHash(ctx context.Context, hash string) (string, string, error)
	GetKoboDevice(
		ctx context.Context,
		userID string,
		deviceID uuid.UUID,
	) (domain.KoboDevice, error)
	GetLastSeenAt(ctx context.Context, userID string) (*time.Time, error)
	ListKoboDevices(ctx context.Context, userID string) ([]domain.KoboDevice, error)
}
