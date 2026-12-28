package main

// copySeeds has a row in every table of each app. ONE, TWO and FAMILY stand for
// the two people and their family.
func copySeeds() map[string]string {
	return map[string]string{
		"games":  gamesSeed,
		"movies": moviesSeed,
		"feeds":  feedsSeed,
		"food":   foodSeed,
	}
}

const gamesSeed = `
INSERT INTO games.steam_games (id, user_id, name, favourite, last_played)
VALUES (10, 'ONE', E'A\tgame', true, '2026-01-02 10:00+00'),
	(10, 'TWO', 'A game', false, NULL);
INSERT INTO games.steam_achievements
	(name, user_id, game_id, achieved, global_percent)
VALUES ('first', 'ONE', 10, true, 12.50);
INSERT INTO games.steam_wishlist (game_id, user_id, name, priority)
VALUES (20, 'TWO', 'Wanted', 1);
INSERT INTO games.progress (user_id, date, value)
VALUES ('ONE', '2026-01-02', '40.00');
INSERT INTO games.user_integrations (user_id, steam_user_id, updated_at)
VALUES ('ONE', '7656', '2026-01-02 10:00+00');
INSERT INTO games.wikidata_series (steam_app_id, wikidata_qid, fetched_at)
VALUES (10, 'Q1', '2026-01-02 10:00+00')`

const moviesSeed = `
INSERT INTO movies.titles (id, media_type, tmdb_id, title, genres)
VALUES ('11111111-1111-1111-1111-111111111111', 'series', 1, 'A show',
	'{Drama,"Sci-Fi & Fantasy"}');
INSERT INTO movies.seasons (title_id, season_number, episode_count)
VALUES ('11111111-1111-1111-1111-111111111111', 1, 8);
INSERT INTO movies.title_providers
	(title_id, offer_type, provider_id, provider_name)
VALUES ('11111111-1111-1111-1111-111111111111', 'flatrate', 8, 'Stream');
INSERT INTO movies.user_titles
	(id, user_id, title_id, status, watched_at, rating, updated_at)
VALUES ('22222222-2222-2222-2222-222222222222', 'ONE',
		'11111111-1111-1111-1111-111111111111', 'watching',
		ARRAY[NULL, '2026-01-02 10:00+00']::timestamptz[], 4,
		'2026-01-02 10:00+00'),
	('33333333-3333-3333-3333-333333333333', 'family:FAMILY',
		'11111111-1111-1111-1111-111111111111', 'want', '{}', NULL,
		'2026-01-02 10:00+00');
INSERT INTO movies.user_seasons (user_title_id, season_number, watched_at)
VALUES ('22222222-2222-2222-2222-222222222222', 1,
	ARRAY['2026-01-02 10:00+00']::timestamptz[]);
INSERT INTO movies.user_settings (user_id, provider_ids)
VALUES ('TWO', '{8}')`

const feedsSeed = `
INSERT INTO feeds.feeds (id, user_id, url, source_type, inbound_token,
	updated_at)
VALUES ('11111111-1111-1111-1111-111111111111', 'ONE',
		'https://example.com/rss', 'rss', NULL, '2026-01-02 10:00+00'),
	('44444444-4444-4444-4444-444444444444', 'TWO', NULL, 'email',
		'hash-of-an-address', '2026-01-02 10:00+00');
INSERT INTO feeds.filter_rules (id, user_id, feed_id, kind, value)
VALUES ('55555555-5555-5555-5555-555555555555', 'ONE', NULL, 'title', 'ad');
INSERT INTO feeds.items (id, feed_id, guid, title, content_html, categories,
	bookmarked, filtered_rule_id)
VALUES ('66666666-6666-6666-6666-666666666666',
	'11111111-1111-1111-1111-111111111111', 'g', 'Post',
	E'<p>two\nlines \\ back</p>', '{go}', true,
	'55555555-5555-5555-5555-555555555555');
INSERT INTO feeds.item_signals (user_id, item_id, feed_id, kind)
VALUES ('ONE', '66666666-6666-6666-6666-666666666666',
	'11111111-1111-1111-1111-111111111111', 'read');
INSERT INTO feeds.dismissed_rule_suggestions (user_id, feed_id, category)
VALUES ('ONE', '11111111-1111-1111-1111-111111111111', 'go');
INSERT INTO feeds.dismissed_drop_suggestions (user_id, feed_id)
VALUES ('ONE', '11111111-1111-1111-1111-111111111111');
INSERT INTO feeds.email_preferences (user_id, daily_email, last_sent_on)
VALUES ('TWO', false, '2026-01-02')`

const foodSeed = `
INSERT INTO recipes.recipes (id, user_id, name, updated_at)
VALUES ('11111111-1111-1111-1111-111111111111', 'ONE', 'Soup',
	'2026-01-02 10:00+00');
INSERT INTO recipes.ingredients (recipe_id, name, amount, unit)
VALUES ('11111111-1111-1111-1111-111111111111', 'leek', 1.5, 'kg');
INSERT INTO mealplans.plans (id, owner_user_id, name, ical_token)
VALUES ('22222222-2222-2222-2222-222222222222', 'TWO', 'Week',
	'77777777-7777-7777-7777-777777777777');
INSERT INTO mealplans.plan_meals (plan_id, meal_date, meal_slot, recipe_id)
VALUES ('22222222-2222-2222-2222-222222222222', '2026-01-02', 'noon',
	'11111111-1111-1111-1111-111111111111');
INSERT INTO shoppinglist.custom_items (name, owner_user_id)
VALUES ('soap', 'ONE'), ('left behind', NULL);
INSERT INTO shoppinglist.item_aliases (owner_user_id, alias, canonical)
VALUES ('TWO', 'leeks', 'leek');
INSERT INTO shoppinglist.categories (id, family_id, name)
VALUES ('33333333-3333-3333-3333-333333333333', 'FAMILY', 'Fresh');
INSERT INTO shoppinglist.item_categories (family_id, name, category_id)
VALUES ('FAMILY', 'leek', '33333333-3333-3333-3333-333333333333');
INSERT INTO shoppinglist.stores (id, user_id, name)
VALUES ('44444444-4444-4444-4444-444444444444', 'ONE', 'Shop');
INSERT INTO shoppinglist.store_categories (store_id, category_id)
VALUES ('44444444-4444-4444-4444-444444444444',
	'33333333-3333-3333-3333-333333333333')`
