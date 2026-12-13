-- +goose Up
-- +goose StatementBegin
-- Wikidata facts are global, so rows are keyed by Steam app id, not user.
-- An empty series_qid records that the game was looked up and has no series.
CREATE TABLE games.wikidata_series (
    steam_app_id BIGINT PRIMARY KEY,
    wikidata_qid TEXT NOT NULL DEFAULT '',
    series_qid TEXT NOT NULL DEFAULT '',
    series_label TEXT NOT NULL DEFAULT '',
    position TEXT NOT NULL DEFAULT '',
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE games.wikidata_series;
-- +goose StatementEnd
