-- +goose Up
-- Calendars use a personal key from Pocket ID now; the plan keeps no link.
ALTER TABLE mealplans.plans DROP COLUMN ical_token;

-- +goose Down
ALTER TABLE mealplans.plans
ADD COLUMN ical_token UUID NOT NULL UNIQUE DEFAULT gen_random_uuid();
