-- +goose Up
-- Kobo keys come from Pocket ID now; the app keeps no key. A device is known by
-- the serial it sends.
ALTER TABLE books.kobo_devices DROP COLUMN token_hash;
ALTER TABLE books.kobo_devices ADD COLUMN device_id TEXT;
CREATE UNIQUE INDEX idx_kobo_devices_user_device
ON books.kobo_devices (user_id, device_id)
WHERE device_id IS NOT NULL;

-- +goose Down
DROP INDEX books.idx_kobo_devices_user_device;
ALTER TABLE books.kobo_devices DROP COLUMN device_id;
ALTER TABLE books.kobo_devices
ADD COLUMN token_hash TEXT NOT NULL UNIQUE DEFAULT gen_random_uuid()::TEXT;
