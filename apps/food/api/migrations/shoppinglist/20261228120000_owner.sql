-- +goose Up
-- +goose StatementBegin
-- What someone makes stays theirs; a family only lets others use it. So items
-- and merges get an owner. Nobody knows who made the existing ones: they go to
-- whoever is in that family longest. An empty family's rows keep none, and
-- nobody sees them, as before. family_id is no longer used.
ALTER TABLE shoppinglist.custom_items
ADD COLUMN owner_user_id TEXT,
ALTER COLUMN family_id DROP NOT NULL;
ALTER TABLE shoppinglist.item_aliases
ADD COLUMN owner_user_id TEXT,
DROP CONSTRAINT item_aliases_pkey,
ALTER COLUMN family_id DROP NOT NULL;

UPDATE shoppinglist.custom_items SET owner_user_id = (
    SELECT fm.user_id FROM global.family_members AS fm
    WHERE fm.family_id = custom_items.family_id
    ORDER BY fm.joined_at, fm.user_id LIMIT 1
);
UPDATE shoppinglist.item_aliases SET owner_user_id = (
    SELECT fm.user_id FROM global.family_members AS fm
    WHERE fm.family_id = item_aliases.family_id
    ORDER BY fm.joined_at, fm.user_id LIMIT 1
);

CREATE INDEX idx_custom_items_owner
ON shoppinglist.custom_items (owner_user_id);
CREATE UNIQUE INDEX idx_item_aliases_owner_alias
ON shoppinglist.item_aliases (owner_user_id, alias);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX shoppinglist.idx_item_aliases_owner_alias;
DROP INDEX shoppinglist.idx_custom_items_owner;
ALTER TABLE shoppinglist.item_aliases DROP COLUMN owner_user_id;
ALTER TABLE shoppinglist.custom_items DROP COLUMN owner_user_id;
-- +goose StatementEnd
