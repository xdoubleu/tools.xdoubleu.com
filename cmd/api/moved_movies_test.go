package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/consumption"
	"tools.xdoubleu.com/platform/api/family"
)

// familyApp is the Family app: who is in which family there. Anyone else is in one of
// their own, and there is no answer for who is in none.
type familyApp map[string]uuid.UUID

func (f familyApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	person := strings.Split(r.URL.Path, "/")[2]
	id, ok := f[person]
	if !ok {
		id = uuid.New()
	}
	if id == uuid.Nil || r.Header.Get("Authorization") != "Bearer the key" {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_, _ = w.Write([]byte(`{"id":"` + id.String() + `","members":["` + person + `"]}`))
}

// oldFamily puts people in one family on this server, and returns its shared list.
func oldFamily(t *testing.T, people ...string) string {
	t.Helper()
	here := family.NewFamilyRepository(testApp.db)
	id, err := here.EnsureFamily(t.Context(), people[0])
	require.NoError(t, err)
	for _, person := range people[1:] {
		_, err = testApp.db.Exec(t.Context(), `
			INSERT INTO global.family_members (user_id, family_id) VALUES ($1, $2)`,
			person, id)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_, _ = testApp.db.Exec(context.Background(),
			"DELETE FROM global.families WHERE id = $1", id)
	})
	return consumption.SharedSubject(id)
}

// movedMoviesOn is what the old server has of Movies, with Movies' own database and
// the Family app.
func movedMoviesOn(t *testing.T, app familyApp) (movedMovies, *pgxpool.Pool) {
	t.Helper()
	_, name := serviceDBNames(t)
	_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)
	own := serviceDBPool(t, "", name)
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	cfg, logger := testApp.config, logging.NewNopLogger()
	cfg.MoviesDBDsn = serviceDBURL(t, "", name)
	cfg.FamilyAddress, cfg.MoviesFamilyKey = server.URL, "the key"
	require.NoError(t, movies.New(t.Context(), nil, logger, cfg, own, nil).
		ApplyMigrations(t.Context(), own))
	moved := newMovedMovies(t.Context(), testApp.auth, logger, cfg, testApp.db,
		family.NewFamilyRepository(testApp.db))
	t.Cleanup(func() { _ = moved.Shutdown(t.Context()) })
	return moved, own
}

// onList puts a watched, a wanted and a started title on the list of owner.
func onList(t *testing.T, own *pgxpool.Pool, owner string) {
	t.Helper()
	exec1(t, own, `
		INSERT INTO movies.titles (media_type, tmdb_id, title)
		VALUES ('movie', 1, 'Seen'), ('movie', 2, 'Wanted'), ('movie', 3, 'Started')
		ON CONFLICT DO NOTHING;
		INSERT INTO movies.user_titles (user_id, title_id, status, rating)
		SELECT '`+owner+`', id,
			(ARRAY['watched', 'want', 'watching'])[tmdb_id],
			CASE tmdb_id WHEN 1 THEN 5 END
		FROM movies.titles`)
}

func linkedPerson(t *testing.T) (string, string) {
	t.Helper()
	userID, subject := subjectOf(t, freshTestUser(t)), uuid.NewString()
	linkPocketID(t, userID, subject)
	return userID, subject
}

func TestMovedMoviesReadsTheOwnDatabase(t *testing.T) {
	moved, own := movedMoviesOn(t, familyApp{})
	userID, subject := linkedPerson(t)
	onList(t, own, subject)
	unlinked := subjectOf(t, freshTestUser(t))

	for person, count := range map[string]int{userID: 1, unlinked: 0} {
		seen, err := moved.ListConsumption(t.Context(), person)
		require.NoError(t, err)
		assert.Equal(t, count > 0, len(seen) > 0)
		wanted, err := moved.ListBacklog(t.Context(), person)
		require.NoError(t, err)
		assert.Len(t, wanted, count)
		watching, err := moved.ListWatching(t.Context(), person, 3)
		require.NoError(t, err)
		assert.Len(t, watching, count)
	}
	require.ErrorIs(t, moved.WantTitle(t.Context(), unlinked, "movie:2"), errNotLinked)
	//nolint:exhaustruct // it doesn't get that far
	require.ErrorIs(t, moved.MarkTitleSeen(
		t.Context(), unlinked, "movie:2", consumption.Seen{}), errNotLinked)
	require.Error(t, moved.WantTitle(t.Context(), userID, "movie:none"))
	//nolint:exhaustruct // the title is refused first
	require.Error(t, moved.MarkTitleSeen(
		t.Context(), userID, "movie:none", consumption.Seen{}))
}

// Taste knows a shared list by the family here, Movies by the one in Family.
func TestMovedMoviesFindsTheListOfAFamily(t *testing.T) {
	me, mySubject := linkedPerson(t)
	partner, theirSubject := linkedPerson(t)
	together := uuid.New()
	app := familyApp{mySubject: together, theirSubject: together}
	moved, own := movedMoviesOn(t, app)
	subject := oldFamily(t, me, partner)
	onList(t, own, consumption.SharedSubject(together))

	reads := func() int {
		wanted, err := moved.ListBacklog(t.Context(), subject)
		require.NoError(t, err)
		seen, err := moved.ListConsumption(t.Context(), subject)
		require.NoError(t, err)
		assert.Equal(t, len(wanted) > 0, len(seen) > 0)
		return len(wanted)
	}
	assert.Equal(t, 1, reads())
	lists, err := moved.ListSharedSubjects(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{subject}, lists)

	// Whoever left there sees it no longer, though the old family still has them.
	for _, left := range []string{theirSubject, mySubject} {
		app[left] = uuid.New()
		assert.Zero(t, reads())
		lists, err = moved.ListSharedSubjects(t.Context())
		require.NoError(t, err)
		assert.Empty(t, lists)
		app[left] = together
	}

	// Nor does someone Family can't know.
	_, err = testApp.db.Exec(t.Context(),
		"DELETE FROM auth.pocket_id_links WHERE user_id = $1", partner)
	require.NoError(t, err)
	assert.Zero(t, reads())
}

func TestMovedMoviesFailsWithoutAnAnswer(t *testing.T) {
	me, mySubject := linkedPerson(t)
	app := familyApp{mySubject: uuid.New()}
	moved, own := movedMoviesOn(t, app)
	subject := oldFamily(t, me)
	onList(t, own, consumption.SharedSubject(app[mySubject]))
	app[mySubject] = uuid.Nil

	_, err := moved.ListBacklog(t.Context(), subject)
	require.Error(t, err)
	_, err = moved.ListSharedSubjects(t.Context())
	require.Error(t, err)
	_, err = moved.ListConsumption(t.Context(), "family:none")
	require.Error(t, err)

	broken, cancel := context.WithCancel(t.Context())
	cancel()
	for _, who := range []string{me, subject} {
		_, err = moved.ListConsumption(broken, who)
		require.Error(t, err)
	}
	_, err = moved.ListWatching(broken, me, 3)
	require.Error(t, err)
	_, err = moved.FindTitle(broken, me, "movie", "Seen", 0)
	require.Error(t, err)
	_, err = moved.ListSharedSubjects(broken)
	require.Error(t, err)
}
