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
		ctx context.Context, userID, name, serial string,
	) (domain.KoboDevice, error)
	GetKoboDeviceBySerial(
		ctx context.Context, userID, serial string,
	) (domain.KoboDevice, error)
	AuthenticateKoboDevice(
		ctx context.Context, userID, deviceID string,
	) (string, error)
	DeleteKoboDevice(ctx context.Context, userID string, deviceID uuid.UUID) error
	GetKoboDevice(
		ctx context.Context, userID string, deviceID uuid.UUID,
	) (domain.KoboDevice, error)
	GetLastSeenAt(ctx context.Context, userID string) (*time.Time, error)
	ListKoboDevices(ctx context.Context, userID string) ([]domain.KoboDevice, error)
}
