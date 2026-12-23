-- +goose Up
-- +goose StatementBegin
-- A repo may own several Sentry projects (backend + frontend). The single slug
-- becomes a one-element list; an empty slug becomes an empty list.
ALTER TABLE factory.repos
ADD COLUMN IF NOT EXISTS sentry_projects TEXT[] NOT NULL DEFAULT '{}';

UPDATE factory.repos
SET sentry_projects = ARRAY[sentry_project]
WHERE sentry_project <> '';

ALTER TABLE factory.repos DROP COLUMN IF EXISTS sentry_project;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE factory.repos
ADD COLUMN IF NOT EXISTS sentry_project TEXT NOT NULL DEFAULT '';

UPDATE factory.repos
SET sentry_project = sentry_projects[1]
WHERE cardinality(sentry_projects) > 0;

ALTER TABLE factory.repos DROP COLUMN IF EXISTS sentry_projects;
-- +goose StatementEnd
