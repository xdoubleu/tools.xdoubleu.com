-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS family;

-- Apps keep what a family shares under its ID, so a family is never deleted.
CREATE TABLE family.families (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- user_id is a Pocket ID user ID. As the key it allows one family per person.
CREATE TABLE family.members (
    user_id TEXT PRIMARY KEY,
    family_id UUID NOT NULL REFERENCES family.families (id),
    -- The family this person was alone in before joining. They get it back when
    -- they leave; until then nobody is in it.
    alone_family_id UUID UNIQUE REFERENCES family.families (id),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (family_id <> alone_family_id)
);
CREATE INDEX idx_members_family ON family.members (family_id);

-- Kept under an email address, so inviting never tells if it has an account.
CREATE TABLE family.invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    family_id UUID NOT NULL REFERENCES family.families (id),
    from_user_id TEXT NOT NULL,
    email TEXT NOT NULL CHECK (email <> '' AND email = lower(email)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (family_id, email)
);
CREATE INDEX idx_invites_email ON family.invites (email);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP SCHEMA IF EXISTS family CASCADE;
-- +goose StatementEnd
