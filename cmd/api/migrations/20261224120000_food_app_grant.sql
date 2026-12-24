-- Recipes, meal plans and the shopping list are one app, "food", with one
-- grant. Anyone holding any of the three holds it. An agent that had one of
-- them read-only gets read, so no write access appears that it lacked.

-- +goose Up
-- +goose StatementBegin
INSERT INTO global.app_access (user_id, app_name, level)
SELECT
    user_id,
    'food' AS app_name,
    CASE WHEN BOOL_OR(level = 'read') THEN 'read' ELSE 'write' END AS level
FROM global.app_access
WHERE app_name IN ('recipes', 'mealplans', 'shoppinglist')
GROUP BY user_id;

DELETE FROM global.app_access
WHERE app_name IN ('recipes', 'mealplans', 'shoppinglist');

INSERT INTO global.usage_daily (day, app, endpoint, count, bytes)
SELECT
    day,
    'food' AS app,
    endpoint,
    SUM(count) AS count,
    SUM(bytes) AS bytes
FROM global.usage_daily
WHERE app IN ('recipes', 'mealplans', 'shoppinglist')
GROUP BY day, endpoint;

DELETE FROM global.usage_daily
WHERE app IN ('recipes', 'mealplans', 'shoppinglist');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Which of the three a grant came from is gone; the down migration is a no-op.
-- +goose StatementEnd
