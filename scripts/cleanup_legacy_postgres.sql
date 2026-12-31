-- Removes the old shared server's platform and sign-in data from the old
-- `postgres` database. Run only after taking a backup and verifying that the
-- new per-app databases and Family hold their data: people's rows live there,
-- not in these schemas. Safe to run more than once; DROP SCHEMA IF EXISTS
-- makes a second run a no-op.
--
-- Run inside the Postgres container:
--   psql -U postgres -d postgres -X -v ON_ERROR_STOP=1 -f cleanup_legacy_postgres.sql
--
-- The guard refuses to run against any app's own database.

BEGIN;

DO $$
DECLARE
    old_app_schema text;
    old_app_schemas text[] := ARRAY[
        'books', 'feeds', 'games', 'movies', 'recipes', 'mealplans',
        'shoppinglist', 'learningpaths', 'taste', 'podcasts', 'polls', 'factory'
    ];
BEGIN
    IF current_database() <> 'postgres' THEN
        RAISE EXCEPTION
            'refusing to clean legacy schemas in database %; expected postgres',
            current_database();
    END IF;

    -- Old first-party sign-in, OAuth/OIDC server, passkeys, Pocket ID links,
    -- agent accounts and login failures.
    DROP SCHEMA IF EXISTS auth CASCADE;

    -- Old shared platform tables: app_users/app_access, families/family_members,
    -- job_runs, logs, usage, notifications, OAuth connections, automation, etc.
    DROP SCHEMA IF EXISTS global CASCADE;

    -- Old copies of moved apps, if any remained in the shared database.
    FOREACH old_app_schema IN ARRAY old_app_schemas LOOP
        EXECUTE format('DROP SCHEMA IF EXISTS %I CASCADE', old_app_schema);
    END LOOP;
END
$$;

COMMIT;
