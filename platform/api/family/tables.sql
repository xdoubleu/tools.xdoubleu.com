-- What an app with a database of its own needs of the old server's family
-- tables: its migrations and its family lookups read them.
CREATE SCHEMA IF NOT EXISTS global;

CREATE TABLE IF NOT EXISTS global.families (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS global.family_members (
    user_id TEXT PRIMARY KEY,
    family_id UUID NOT NULL REFERENCES global.families (id) ON DELETE CASCADE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_family_members_family
ON global.family_members (family_id);
