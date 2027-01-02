package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/apps/books/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type KoboDevicesRepository struct {
	db postgres.DB
}

// CreateKoboDevice inserts a new device record and returns the persisted model.
func (r *KoboDevicesRepository) CreateKoboDevice(
	ctx context.Context, userID, name, serial string,
) (domain.KoboDevice, error) {
	row, err := sqlc.New(r.db).CreateKoboDevice(ctx, sqlc.CreateKoboDeviceParams{
		UserID:  userID,
		Name:    name,
		Column3: serial,
	})
	if err != nil {
		return domain.KoboDevice{}, err
	}
	return domain.KoboDevice{
		ID:             row.ID.String(),
		UserID:         row.UserID,
		Name:           row.Name,
		Serial:         row.Serial,
		CreatedAt:      row.CreatedAt,
		LastSeenAt:     row.LastSeenAt,
		LoggingEnabled: false,
	}, nil
}

// GetKoboDeviceBySerial finds one of the user's devices by its serial.
func (r *KoboDevicesRepository) GetKoboDeviceBySerial(
	ctx context.Context, userID, serial string,
) (domain.KoboDevice, error) {
	row, err := sqlc.New(r.db).GetKoboDeviceBySerial(
		ctx, sqlc.GetKoboDeviceBySerialParams{UserID: userID, Serial: &serial},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.KoboDevice{}, database.ErrResourceNotFound
	}
	if err != nil {
		return domain.KoboDevice{}, err
	}
	return domain.KoboDevice{
		ID:             row.ID.String(),
		UserID:         row.UserID,
		Name:           row.Name,
		Serial:         row.Serial,
		CreatedAt:      row.CreatedAt,
		LastSeenAt:     row.LastSeenAt,
		LoggingEnabled: false,
	}, nil
}

// ListKoboDevices returns all devices for a user, oldest first.
func (r *KoboDevicesRepository) ListKoboDevices(
	ctx context.Context,
	userID string,
) ([]domain.KoboDevice, error) {
	rows, err := sqlc.New(r.db).ListKoboDevices(ctx, userID)
	if err != nil {
		return nil, err
	}
	var devices []domain.KoboDevice
	for _, row := range rows {
		devices = append(devices, domain.KoboDevice{
			ID:             row.ID.String(),
			UserID:         row.UserID,
			Name:           row.Name,
			Serial:         row.Serial,
			CreatedAt:      row.CreatedAt,
			LastSeenAt:     row.LastSeenAt,
			LoggingEnabled: false,
		})
	}
	return devices, nil
}

// GetKoboDevice returns a single device by ID, scoped to the owning user.
// Returns database.ErrResourceNotFound when no matching row exists.
func (r *KoboDevicesRepository) GetKoboDevice(
	ctx context.Context,
	userID string,
	deviceID uuid.UUID,
) (domain.KoboDevice, error) {
	row, err := sqlc.New(r.db).GetKoboDevice(ctx, sqlc.GetKoboDeviceParams{
		ID: deviceID, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.KoboDevice{}, database.ErrResourceNotFound
	}
	if err != nil {
		return domain.KoboDevice{}, err
	}
	return domain.KoboDevice{
		ID:             row.ID.String(),
		UserID:         row.UserID,
		Name:           row.Name,
		Serial:         row.Serial,
		CreatedAt:      row.CreatedAt,
		LastSeenAt:     row.LastSeenAt,
		LoggingEnabled: false,
	}, nil
}

// DeleteKoboDevice removes a device by ID, scoped to the owning user.
func (r *KoboDevicesRepository) DeleteKoboDevice(
	ctx context.Context,
	userID string,
	deviceID uuid.UUID,
) error {
	done, err := sqlc.New(r.db).DeleteKoboDevice(
		ctx, sqlc.DeleteKoboDeviceParams{ID: deviceID, UserID: userID},
	)
	if err != nil {
		return err
	}
	if done == 0 {
		return database.ErrResourceNotFound
	}
	return nil
}

// AuthenticateKoboDevice records that the device synced. A device known by its
// serial is matched directly; otherwise the newest connected device of the
// user that hasn't synced yet takes this serial.
func (r *KoboDevicesRepository) AuthenticateKoboDevice(
	ctx context.Context, userID, deviceID string,
) (string, error) {
	q := sqlc.New(r.db)
	id, err := q.AuthenticateKoboDevice(ctx, sqlc.AuthenticateKoboDeviceParams{
		UserID: userID, DeviceID: &deviceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		id, err = q.AuthenticateKoboDeviceUnclaimed(
			ctx, sqlc.AuthenticateKoboDeviceUnclaimedParams{
				UserID: userID, DeviceID: &deviceID,
			},
		)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", database.ErrResourceNotFound
	}
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

// GetLastSeenAt returns the most recent Kobo sync across the user's devices,
// or nil when the user has no devices (or none has synced yet).
func (r *KoboDevicesRepository) GetLastSeenAt(
	ctx context.Context,
	userID string,
) (*time.Time, error) {
	lastSeen, err := sqlc.New(r.db).GetKoboLastSeenAt(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		//nolint:nilnil // no devices means no sync yet
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return lastSeen, nil
}
