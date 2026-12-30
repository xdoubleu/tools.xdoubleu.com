package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/family"
)

// seeded is a move with data in every table of the app, ready to run.
func seeded(t *testing.T, app string) *move {
	t.Helper()
	m := newMove(t, app)
	exec1(t, m.old, m.fill(copySeeds()[app]))
	m.joinFamily(t, m.oneSubject, m.twoSubject)
	return m
}

// movesFamily reports whether the app's family rows move to Family's own IDs.
func movesFamily(app string) bool { return app == "movies" || app == "taste" }

// asLive gives two tables of Games the columns they have on the server, which are
// older than the migrations.
func (m *move) asLive(t *testing.T) {
	t.Helper()
	exec1(t, m.old, `
		ALTER TABLE games.steam_achievements ALTER user_id TYPE VARCHAR;
		ALTER TABLE games.steam_games ALTER user_id TYPE VARCHAR`)
}

// A column nobody thought of may not keep an old ID unnoticed.
func TestCopyAppData_StopsOnAnOldIDThatIsLeft(t *testing.T) {
	m := seeded(t, "games")
	exec1(t, m.old, m.fill(`
		ALTER TABLE games.steam_games ADD COLUMN lent_to TEXT;
		UPDATE games.steam_games SET lent_to = 'ONE'`))

	out, err := m.run(t)

	require.Error(t, err)
	assert.Contains(t, out, "still have an old ID")
	assert.NotContains(t, out, m.one)
	assert.False(t, m.copied(t))
}

func TestCopyAppData(t *testing.T) {
	for app := range copySeeds() {
		t.Run(app, func(t *testing.T) {
			m := newMove(t, app)
			m.asLive(t)
			exec1(t, m.old, m.fill(copySeeds()[app]))
			newFamily := m.joinFamily(t, m.oneSubject, m.twoSubject)
			renamed := []string{m.one, m.oneSubject, m.two, m.twoSubject}
			if movesFamily(app) {
				renamed = append(renamed, m.family, newFamily)
			}
			replacer := strings.NewReplacer(renamed...)
			before := map[string][]string{}
			for _, table := range m.tables(t) {
				before[table] = rowsOf(t, m.old, table)
				require.NotEmpty(t, before[table], "no row to copy in %s", table)
			}

			out := m.mustRun(t)
			assert.NotContains(t, out, m.oneSubject)
			assert.Contains(t, out, m.tables(t)[0]+": ")
			for table, rows := range before {
				want := make([]string, len(rows))
				for i, row := range rows {
					want[i] = replacer.Replace(row)
				}
				got := rowsOf(t, m.own, table)
				// Movies' list and Taste's shared rows moved to Family's family, which was added.
				if movesFamily(app) && table == "global.families" {
					assert.Subset(t, got, rows)
					continue
				}
				assert.ElementsMatch(t, want, got, table)
				assert.ElementsMatch(t, rows, rowsOf(t, m.old, table), table)
			}

			// The app starts on it, as its own user.
			require.NoError(t, standalone(t, app).ApplyMigrations(t.Context(), m.own))

			// Running it again brings nothing back and doubles nothing.
			exec1(t, m.old, "DELETE FROM auth.pocket_id_links")
			table := m.tables(t)[0]
			count := len(rowsOf(t, m.own, table))
			assert.Contains(t, m.mustRun(t), "copied before")
			assert.Len(t, rowsOf(t, m.own, table), count)
		})
	}
}

func TestCopyAppData_HalfwayFailureLeavesNothing(t *testing.T) {
	for app := range copySeeds() {
		t.Run(app, func(t *testing.T) {
			m := seeded(t, app)
			m.wrapPgDump(t, `"$REAL" "$@" | head -n 60; exit 1`)

			out, err := m.run(t)

			require.Error(t, err, out)
			assert.False(t, m.copied(t))

			m.env = nil
			m.mustRun(t)
			assert.True(t, m.copied(t))
		})
	}
}

func TestCopyAppData_StopsForARowAddedMeanwhile(t *testing.T) {
	m := seeded(t, "games")
	m.wrapPgDump(t, `psql -U postgres -d "$OLD_DB" -q -c "insert into
		games.progress values ('late', '2026-01-03', '1')"
exec "$REAL" "$@"`)

	out, err := m.run(t)

	require.Error(t, err)
	assert.Contains(t, out, "games.progress: 1 rows in the old database, 2 copied")
	assert.False(t, m.copied(t))
}

func TestCopyAppData_StopsForAnAccountThatIsNotLinked(t *testing.T) {
	for app, orphan := range map[string]struct{ table, insert string }{
		"games": {"games.progress", `INSERT INTO games.progress
			VALUES ('nobody', '2026-01-02', '1')`},
		"movies": {"movies.user_settings", `INSERT INTO movies.user_settings
			(user_id) VALUES ('nobody')`},
		"feeds": {"feeds.email_preferences", `INSERT INTO feeds.email_preferences
			(user_id) VALUES ('nobody')`},
		"books": {"books.shelves", `INSERT INTO books.shelves (user_id, name)
			VALUES ('nobody', 'secret shelf')`},
		"food": {"recipes.recipes", `INSERT INTO recipes.recipes (user_id, name)
			VALUES ('nobody', 'secret dish')`},
		"learningpaths": {"learningpaths.learning_paths",
			`INSERT INTO learningpaths.learning_paths
			(user_id, title) VALUES ('nobody', 'secret path')`},
		"taste": {"taste.profiles",
			`INSERT INTO taste.profiles (user_id) VALUES ('nobody')`},
	} {
		t.Run(app, func(t *testing.T) {
			m := seeded(t, app)
			exec1(t, m.old, orphan.insert)

			out, err := m.run(t)

			require.Error(t, err)
			assert.Contains(t, out, orphan.table+": 1 rows of an account without")
			assert.Contains(t, out, "isn't linked to Pocket ID")
			assert.NotContains(t, out, "secret dish")
			assert.False(t, m.copied(t))

			m.env = []string{"KEEP_UNLINKED=1"}
			m.mustRun(t)
			assert.Len(t, rowsOf(t, m.own, orphan.table),
				len(rowsOf(t, m.old, orphan.table)))
		})
	}
}

func TestCopyAppData_FoodBelongsToPeople(t *testing.T) {
	m := seeded(t, "food")
	m.mustRun(t)

	assert.ElementsMatch(t, []string{m.oneSubject, m.twoSubject}, column(t, m.own, `
		SELECT user_id FROM recipes.recipes
		UNION SELECT owner_user_id FROM mealplans.plans
		UNION SELECT owner_user_id FROM shoppinglist.custom_items
			WHERE owner_user_id IS NOT NULL
		UNION SELECT owner_user_id FROM shoppinglist.item_aliases
		UNION SELECT user_id FROM shoppinglist.stores`))
	// Who shares with whom comes along, so they see each other's as before.
	people, err := family.NewFamilyRepository(m.own).People(t.Context(), m.oneSubject)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{m.oneSubject, m.twoSubject}, people)
}

func TestCopyAppData_SharedListNeedsItsFamilyInFamily(t *testing.T) {
	m := newMove(t, "movies")
	exec1(t, m.old, m.fill(moviesSeed))
	m.joinFamily(t, m.oneSubject)

	out, err := m.run(t)

	require.Error(t, err)
	assert.Contains(t, out, "are not together in Family yet")
	assert.False(t, m.copied(t))

	// A family that everyone left has no one to ask.
	exec1(t, m.old, "DELETE FROM global.family_members")
	assert.Contains(t, m.mustRun(t), "empty family")
}

func TestCopyAppData_Refuses(t *testing.T) {
	m := newMove(t, "games")

	exec1(t, m.own, "CREATE SCHEMA games")
	out, err := m.run(t)
	require.Error(t, err)
	assert.Contains(t, out, "already started")

	m.newName = "missing"
	out, err = m.run(t)
	require.Error(t, err)
	assert.Contains(t, out, "no database")

	m.app = "polls"
	out, err = m.run(t)
	require.Error(t, err)
	assert.Contains(t, out, "usage")
}

// Each app's own program starts on an empty database, and Food's also on one
// that migrated long ago.
func TestAppsStartOnAnEmptyDatabase(t *testing.T) {
	for app := range copySeeds() {
		t.Run(app, func(t *testing.T) {
			role, name := serviceDBNames(t)
			ensureServiceDB(t, role, name)
			db := serviceDBPool(t, role, name)

			require.NoError(t, standalone(t, app).ApplyMigrations(t.Context(), db))
			require.NoError(t, standalone(t, app).ApplyMigrations(t.Context(), db))

			if app == "food" || app == "movies" {
				people, err := family.NewFamilyRepository(db).People(t.Context(), "a")
				require.NoError(t, err)
				assert.Equal(t, []string{"a"}, people)
			}
		})
	}

	t.Run("food on the old database", func(t *testing.T) {
		m := newMove(t, "food")
		members := rowsOf(t, m.old, "global.family_members")

		require.NoError(t, standalone(t, "food").ApplyMigrations(t.Context(), m.old))

		assert.ElementsMatch(t, members, rowsOf(t, m.old, "global.family_members"))
	})
}

// Someone without Pocket ID who only has a family has nothing to lose in the app.
func TestCopyAppData_AMemberWithoutDataStopsNothing(t *testing.T) {
	for _, app := range []string{"movies", "food"} {
		t.Run(app, func(t *testing.T) {
			m := seeded(t, app)
			exec1(t, m.old, `
				WITH f AS (INSERT INTO global.families DEFAULT VALUES RETURNING id)
				INSERT INTO global.family_members (user_id, family_id)
				SELECT gen_random_uuid(), id FROM f`)

			assert.Contains(t, m.mustRun(t), "1 rows of an account without Pocket ID")
			assert.True(t, m.copied(t))
		})
	}
}
