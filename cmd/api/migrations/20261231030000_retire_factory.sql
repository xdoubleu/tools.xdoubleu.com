-- +goose Up
-- +goose StatementBegin
-- The legacy factory app, board and runner are gone, and local agent accounts
-- are replaced by Pocket ID clients. Drop the old factory schema in this
-- database and the local agent/routine identities that only the factory used;
-- people's rows and other apps' data stay.
DROP SCHEMA IF EXISTS factory CASCADE;

DELETE FROM global.agent_account_clients;

DELETE FROM auth.oauth2_used_values
WHERE client_id = 'routines' OR client_id LIKE 'agent-%';

DELETE FROM global.app_access
WHERE app_name = 'factory'
   OR user_id = '131220c3-7027-4f72-b714-b6ecb114d19d'
   OR user_id IN (
       SELECT id
       FROM global.app_users
       WHERE role IN ('agent', 'service')
   )
   OR user_id IN (SELECT user_id::TEXT FROM global.agent_accounts);

DELETE FROM auth.oauth2_clients
WHERE id = 'routines' OR id LIKE 'agent-%';

DELETE FROM auth.users
WHERE id = '131220c3-7027-4f72-b714-b6ecb114d19d'
   OR email = 'routines@service.invalid'
   OR email LIKE 'agent-%@agent.invalid'
   OR id IN (SELECT user_id FROM global.agent_accounts);

DELETE FROM global.app_users
WHERE id = '131220c3-7027-4f72-b714-b6ecb114d19d'
   OR id IN (SELECT user_id::TEXT FROM global.agent_accounts)
   OR role IN ('agent', 'service');

DROP TABLE IF EXISTS global.agent_account_clients;
DROP TABLE IF EXISTS global.agent_accounts;

ALTER TABLE global.app_users DROP CONSTRAINT IF EXISTS app_users_role_check;
ALTER TABLE global.app_users ADD CONSTRAINT app_users_role_check
CHECK (role IN ('admin', 'user'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Irreversible: the legacy factory data and local agent accounts are gone.
SELECT 1;
-- +goose StatementEnd
