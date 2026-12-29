package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/kit/api/database"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

type KoboDevicesRepository struct {
	db postgres.DB
}

// CreateKoboDevice inserts a new device record and returns the persisted model.
func (r *KoboDevicesRepository) CreateKoboDevice(
	ctx context.Context, userID, name, serial string,
) (domain.KoboDevice, error) {
	var d domain.KoboDevice
	err := r.db.QueryRow(ctx, `
		INSERT INTO books.kobo_devices (user_id, name, serial)
		VALUES ($1, $2, NULLIF($3, ''))
		RETURNING id, user_id, name, COALESCE(serial, ''), created_at, last_seen_at
	`, userID, name, serial).Scan(
		&d.ID, &d.UserID, &d.Name, &d.Serial, &d.CreatedAt, &d.LastSeenAt,
	)
	return d, err
}

// GetKoboDeviceBySerial finds one of the user's devices by its serial.
func (r *KoboDevicesRepository) GetKoboDeviceBySerial(
	ctx context.Context, userID, serial string,
) (domain.KoboDevice, error) {
	var d domain.KoboDevice
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, name, COALESCE(serial, ''), created_at, last_seen_at
		FROM books.kobo_devices
		WHERE user_id = $1 AND serial = $2
		ORDER BY created_at DESC
		LIMIT 1
	`, userID, serial).Scan(
		&d.ID, &d.UserID, &d.Name, &d.Serial, &d.CreatedAt, &d.LastSeenAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.KoboDevice{}, database.ErrResourceNotFound
	}
	return d, err
}

// ListKoboDevices returns all devices for a user, oldest first.
func (r *KoboDevicesRepository) ListKoboDevices(
	ctx context.Context,
	userID string,
) ([]domain.KoboDevice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, user_id, name, COALESCE(serial, ''), created_at, last_seen_at
		FROM books.kobo_devices
		WHERE user_id = $1
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var devices []domain.KoboDevice
	for rows.Next() {
		var d domain.KoboDevice
		if err = rows.Scan(
			&d.ID, &d.UserID, &d.Name, &d.Serial, &d.CreatedAt, &d.LastSeenAt,
		); err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

// GetKoboDevice returns a single device by ID, scoped to the owning user.
// Returns database.ErrResourceNotFound when no matching row exists.
func (r *KoboDevicesRepository) GetKoboDevice(
	ctx context.Context,
	userID string,
	deviceID uuid.UUID,
) (domain.KoboDevice, error) {
	var d domain.KoboDevice
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, name, COALESCE(serial, ''), created_at, last_seen_at
		FROM books.kobo_devices
		WHERE id = $1 AND user_id = $2
	`, deviceID, userID).Scan(
		&d.ID, &d.UserID, &d.Name, &d.Serial, &d.CreatedAt, &d.LastSeenAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.KoboDevice{}, database.ErrResourceNotFound
	}
	return d, err
}

// DeleteKoboDevice removes a device by ID, scoped to the owning user.
func (r *KoboDevicesRepository) DeleteKoboDevice(
	ctx context.Context,
	userID string,
	deviceID uuid.UUID,
) error {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM books.kobo_devices WHERE id = $1 AND user_id = $2
	`, deviceID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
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
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		UPDATE books.kobo_devices
		SET device_id = COALESCE(device_id, $2), last_seen_at = now()
		WHERE user_id = $1 AND (device_id = $2 OR serial = $2)
		RETURNING id
	`, userID, deviceID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = r.db.QueryRow(ctx, `
			UPDATE books.kobo_devices
			SET device_id = $2, last_seen_at = now()
			WHERE id = (
				SELECT id FROM books.kobo_devices
				WHERE user_id = $1 AND device_id IS NULL
				ORDER BY created_at DESC
				LIMIT 1
			)
			RETURNING id
		`, userID, deviceID).Scan(&id)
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
	var lastSeen *time.Time
	err := r.db.QueryRow(ctx, `
		SELECT max(last_seen_at) FROM books.kobo_devices WHERE user_id = $1
	`, userID).Scan(&lastSeen)
	if err != nil {
		return nil, err
	}
	return lastSeen, nil
}
