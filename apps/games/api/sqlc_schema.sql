-- The final shape of the games tables for sqlc. The migrations assemble it
-- conditionally (adopting the old backlog schema when present), which sqlc
-- cannot follow; keep this in step with migrations/ when a table changes.
CREATE SCHEMA IF NOT EXISTS games;

CREATE TABLE games.steam_games (
    id BIGINT NOT NULL,
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    is_delisted BOOL NOT NULL DEFAULT FALSE,
    completion_rate VARCHAR NOT NULL DEFAULT '0.00',
    contribution REAL NOT NULL DEFAULT 0,
    playtime_forever BIGINT NOT NULL DEFAULT 0,
    image_url TEXT NOT NULL DEFAULT '',
    last_synced_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    favourite BOOLEAN NOT NULL DEFAULT FALSE,
    last_played TIMESTAMPTZ,
    in_completion_average BOOLEAN NOT NULL DEFAULT TRUE,
    co_op BOOLEAN NOT NULL DEFAULT FALSE,
    small_capsule_url TEXT NOT NULL DEFAULT '',
    header_url TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (id, user_id)
);

CREATE TABLE games.steam_achievements (
    name TEXT NOT NULL,
    user_id TEXT NOT NULL,
    game_id BIGINT NOT NULL,
    achieved BOOL NOT NULL DEFAULT FALSE,
    unlock_time TIMESTAMPTZ,
    display_name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    global_percent NUMERIC(6, 2),
    icon_url TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (name, user_id, game_id),
    FOREIGN KEY (game_id, user_id) REFERENCES games.steam_games (id, user_id)
        ON DELETE CASCADE
);

CREATE TABLE games.progress (
    user_id TEXT NOT NULL,
    date DATE NOT NULL,
    value VARCHAR NOT NULL,
    PRIMARY KEY (user_id, date)
);

CREATE TABLE games.user_integrations (
    user_id TEXT PRIMARY KEY,
    steam_user_id TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE games.steam_wishlist (
    game_id BIGINT NOT NULL,
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    image_url TEXT NOT NULL DEFAULT '',
    priority INT NOT NULL DEFAULT 0,
    added_at TIMESTAMPTZ,
    small_capsule_url TEXT NOT NULL DEFAULT '',
    header_url TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, game_id)
);

CREATE TABLE games.wikidata_series (
    steam_app_id BIGINT PRIMARY KEY,
    wikidata_qid TEXT NOT NULL DEFAULT '',
    series_qid TEXT NOT NULL DEFAULT '',
    series_label TEXT NOT NULL DEFAULT '',
    position TEXT NOT NULL DEFAULT '',
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
