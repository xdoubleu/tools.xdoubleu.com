package main

import (
	"context"
	"os"
	"os/exec"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
)

// move is an app's data on its way from the old database to the app's own.
type move struct {
	file             string
	oldName, newName string
	old, own         *pgxpool.Pool
}

type migrator interface {
	ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error
}

// newMove makes both databases, with the app's tables in each.
func newMove(t *testing.T, file string, app migrator) move {
	t.Helper()
	var m move
	m.file = file
	_, m.oldName = serviceDBNames(t)
	_, m.newName = serviceDBNames(t)
	for _, name := range []string{m.oldName, m.newName} {
		_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
		require.NoError(t, err)
	}
	m.old = serviceDBPool(t, "", m.oldName)
	m.own = serviceDBPool(t, "", m.newName)
	migrateServiceDB(t, m.old)
	for _, db := range []*pgxpool.Pool{m.old, m.own} {
		require.NoError(t, app.ApplyMigrations(t.Context(), db))
	}
	return m
}

// person adds an account, linked to the Pocket ID account it returns second.
func (m move) person(t *testing.T) (string, string) {
	t.Helper()
	id, subject := uuid.NewString(), uuid.NewString()
	_, err := m.old.Exec(t.Context(),
		"INSERT INTO auth.users (id, email) VALUES ($1, $2)", id, id+"@example.com")
	require.NoError(t, err)
	require.NoError(t, pocketidadapters.NewLinks(m.old).Link(t.Context(), id,
		pocketid.Identity{Subject: subject, Username: id}))
	return id, subject
}

// run does what the deploy does, with these databases instead of the real ones.
func (m move) run(t *testing.T) (string, error) {
	t.Helper()
	conn, err := pgx.ParseConfig(testApp.config.DBDsn)
	require.NoError(t, err)
	script, err := os.Open("../../scripts/" + m.file)
	require.NoError(t, err)
	defer script.Close()
	cmd := exec.CommandContext(t.Context(), "psql", "-U", conn.User, "-q",
		"-v", "old="+m.oldName, "-v", "new="+m.newName)
	cmd.Stdin = script
	cmd.Env = append(os.Environ(),
		"PGHOST="+conn.Host, "PGPASSWORD="+conn.Password, "PGDATABASE=postgres")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (m move) mustRun(t *testing.T) {
	t.Helper()
	out, err := m.run(t)
	require.NoError(t, err, out)
}

// rows returns what a query gives in the app's own database, a line per row.
func (m move) rows(t *testing.T, query string) []string {
	t.Helper()
	rows, err := m.own.Query(t.Context(), query)
	require.NoError(t, err)
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	return lines
}

func TestCopyTrains(t *testing.T) {
	//nolint:exhaustruct // only its migrations are used
	app := trains.New(t.Context(), nil, logging.NewNopLogger(), config.Config{}, nil)
	m := newMove(t, "copy_trains.sql", app)
	one, oneSubject := m.person(t)
	two, twoSubject := m.person(t)
	save := func(db *pgxpool.Pool, person, label, from, to string) {
		_, err := db.Exec(t.Context(), `
			INSERT INTO trains.saved_commutes
				(user_id, label, origin_stop_id, destination_stop_id)
			VALUES ($1, $2, $3, $4)`, person, label, from, to)
		require.NoError(t, err)
	}
	save(m.old, one, "Work; tab\there", "a", "b")
	save(m.old, one, "Home", "b", "a")
	save(m.old, two, "Work", "a", "b")
	// Saved on the new address before the move.
	save(m.own, twoSubject, "Mine already", "a", "b")

	const all = `SELECT user_id || ' ' || label FROM trains.saved_commutes`
	m.mustRun(t)
	want := []string{
		oneSubject + " Work; tab\there", oneSubject + " Home",
		twoSubject + " Mine already",
	}
	assert.ElementsMatch(t, want, m.rows(t, all))

	// The next deploy doesn't bring back what was removed since.
	_, err := m.own.Exec(t.Context(),
		"DELETE FROM trains.saved_commutes WHERE label = 'Home'")
	require.NoError(t, err)
	m.mustRun(t)
	assert.Len(t, m.rows(t, all), 2)

	var left int
	require.NoError(t, m.old.QueryRow(t.Context(),
		"SELECT count(*) FROM trains.saved_commutes").Scan(&left))
	assert.Equal(t, 3, left)
}

func TestCopyTrains_StopsForAnAccountThatIsNotLinked(t *testing.T) {
	//nolint:exhaustruct // only its migrations are used
	app := trains.New(t.Context(), nil, logging.NewNopLogger(), config.Config{}, nil)
	m := newMove(t, "copy_trains.sql", app)
	person, _ := m.person(t)
	_, err := m.old.Exec(t.Context(), `
		INSERT INTO trains.saved_commutes
			(user_id, label, origin_stop_id, destination_stop_id)
		VALUES ($1, 'Work', 'a', 'b'), ('nobody', 'Work', 'a', 'b')`, person)
	require.NoError(t, err)

	out, err := m.run(t)
	require.Error(t, err)
	assert.Contains(t, out, "isn't linked to Pocket ID")
	assert.Empty(t, m.rows(t, "SELECT label FROM trains.saved_commutes"))

	// Once that is solved, the same script finishes the move.
	_, err = m.old.Exec(t.Context(),
		"DELETE FROM trains.saved_commutes WHERE user_id = 'nobody'")
	require.NoError(t, err)
	m.mustRun(t)
	assert.Len(t, m.rows(t, "SELECT label FROM trains.saved_commutes"), 1)
}
