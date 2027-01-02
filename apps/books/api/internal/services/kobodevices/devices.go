package kobodevices

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/common/api/kit/database"
)

// Service manages Kobo e-reader device registrations. The key in a Kobo's
// address belongs to its person and is checked by the gateway; a device is
// known here by the serial it sends.
type Service struct {
	repo DeviceStore
}

// NewService wires the device repository into a Service.
func NewService(repo DeviceStore) *Service {
	return &Service{repo: repo}
}

// RegisterKoboDevice records the Kobo that is connected, reusing a device of
// the same serial.
func (s *Service) RegisterKoboDevice(
	ctx context.Context, userID, name, serial string,
) (domain.KoboDevice, error) {
	if serial != "" {
		device, err := s.repo.GetKoboDeviceBySerial(ctx, userID, serial)
		if err == nil {
			return device, nil
		}
		if !errors.Is(err, database.ErrResourceNotFound) {
			return domain.KoboDevice{}, err
		}
	}
	return s.repo.CreateKoboDevice(ctx, userID, name, serial)
}

// AuthenticateKoboDevice records that the device synced and returns its ID.
func (s *Service) AuthenticateKoboDevice(
	ctx context.Context, userID, deviceID string,
) (string, error) {
	return s.repo.AuthenticateKoboDevice(ctx, userID, deviceID)
}

// ListKoboDevices returns all registered devices for a user.
func (s *Service) ListKoboDevices(
	ctx context.Context,
	userID string,
) ([]domain.KoboDevice, error) {
	return s.repo.ListKoboDevices(ctx, userID)
}

// LastSeenAt is the most recent sync across the user's devices, or nil when
// none has synced.
func (s *Service) LastSeenAt(
	ctx context.Context,
	userID string,
) (*time.Time, error) {
	return s.repo.GetLastSeenAt(ctx, userID)
}

// DisconnectKoboDevice deletes the device record.
func (s *Service) DisconnectKoboDevice(
	ctx context.Context,
	userID string,
	deviceID uuid.UUID,
) error {
	return s.repo.DeleteKoboDevice(ctx, userID, deviceID)
}

// GetKoboDevice returns a single device scoped to the owning user, used to
// verify ownership before per-device debug-logging operations.
func (s *Service) GetKoboDevice(
	ctx context.Context,
	userID string,
	deviceID uuid.UUID,
) (domain.KoboDevice, error) {
	return s.repo.GetKoboDevice(ctx, userID, deviceID)
}
