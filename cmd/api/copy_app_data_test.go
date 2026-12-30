package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
	familyapp "tools.xdoubleu.com/apps/family/api"
	feeds "tools.xdoubleu.com/apps/feeds/api"
	food "tools.xdoubleu.com/apps/food/api"
	games "tools.xdoubleu.com/apps/games/api"
	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	movies "tools.xdoubleu.com/apps/movies/api"
	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
)

type migrator interface {
	ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error
}

// standalone returns the app called name as its own program has it.
func standalone(t *testing.T, name string) migrator {
	t.Helper()
	ctx, logger := t.Context(), logging.NewNopLogger()
	var cfg config.Config
	switch name {
	case "games":
		return games.Standalone{Games: games.New(ctx, nil, logger, cfg, nil)}
	case "movies":
		return movies.Standalone{
			Movies: movies.New(ctx, nil, logger, cfg, nil, nil),
		}
	case "books":
		//nolint:exhaustruct // only its migrations are used
		return books.NewStandalone(ctx, logger, nil, books.Settings{})
	case "feeds":
		return feeds.NewStandalone(ctx, logger, nil, cfg, nil)
	case "learningpaths":
		//nolint:exhaustruct // only its migrations are used
		return learningpaths.NewStandalone(ctx, nil, logger, nil, cfg,
			learningpaths.Elsewhere{})
	case "taste":
		//nolint:exhaustruct // only its migrations are used
		return taste.New(ctx, nil, logger, cfg, nil, nil, nil,
			taste.Catalogs{})
	default:
		//nolint:exhaustruct // only its migrations are used
		return food.Standalone{Food: food.New(ctx, nil, logger, cfg, nil, nil)}
	}
}

// move is an app's data on its way from the old database to the app's own.
type move struct {
	app                          string
	oldName, newName, familyName string
	old, own, families           *pgxpool.Pool
	// Two people in one family: their old ids and their Pocket ID ones.
	one, two, oneSubject, twoSubject string
	family                           string
	env                              []string
}

// newMove makes the old database, the app's empty one and Family's.
func newMove(t *testing.T, app string) *move {
	t.Helper()
	var m move
	m.app = app
	_, m.oldName = serviceDBNames(t)
	role, newName := serviceDBNames(t)
	m.newName = newName
	_, m.familyName = serviceDBNames(t)
	for _, name := range []string{m.oldName, m.familyName} {
		_, err := testApp.db.Exec(t.Context(), "CREATE DATABASE "+name)
		require.NoError(t, err)
	}
	ensureServiceDB(t, role, m.newName)
	m.old = serviceDBPool(t, "", m.oldName)
	m.own = serviceDBPool(t, role, m.newName)
	m.families = serviceDBPool(t, "", m.familyName)
	migrateServiceDB(t, m.old)
	//nolint:exhaustruct // only its migrations are used
	require.NoError(t, familyapp.New(t.Context(), nil, logging.NewNopLogger(),
		config.Config{}, nil, nil).ApplyMigrations(t.Context(), m.families))

	m.one, m.oneSubject = m.person(t)
	m.two, m.twoSubject = m.person(t)
	m.family = uuid.NewString()
	exec1(t, m.old, m.fill(`
		INSERT INTO global.families (id) VALUES ('FAMILY');
		INSERT INTO global.family_members (user_id, family_id)
		VALUES ('ONE', 'FAMILY'), ('TWO', 'FAMILY')`))
	return &m
}

func exec1(t *testing.T, db *pgxpool.Pool, sql string) {
	t.Helper()
	_, err := db.Exec(t.Context(), sql)
	require.NoError(t, err)
}

func (m *move) fill(sql string) string {
	return strings.NewReplacer(
		"ONE", m.one, "TWO", m.two, "FAMILY", m.family,
	).Replace(sql)
}

// person adds an account, linked to the Pocket ID account it returns second.
func (m *move) person(t *testing.T) (string, string) {
	t.Helper()
	id, subject := uuid.NewString(), uuid.NewString()
	_, err := m.old.Exec(t.Context(),
		"INSERT INTO auth.users (id, email) VALUES ($1, $2)", id, id+"@example.com")
	require.NoError(t, err)
	require.NoError(t, pocketidadapters.NewLinks(m.old).Link(t.Context(), id,
		pocketid.Identity{Subject: subject, Username: id}))
	return id, subject
}

// joinFamily puts people in one family in the Family app, and returns it.
func (m *move) joinFamily(t *testing.T, subjects ...string) string {
	t.Helper()
	id := uuid.NewString()
	exec1(t, m.families, "INSERT INTO family.families (id) VALUES ('"+id+"')")
	for _, subject := range subjects {
		exec1(t, m.families, "INSERT INTO family.members (user_id, family_id) "+
			"VALUES ('"+subject+"', '"+id+"')")
	}
	return id
}

// run does what moving the app does, with these databases instead of the real
// ones: a stand-in for ssh runs what it would start in the server's container.
func (m *move) run(t *testing.T) (string, error) {
	t.Helper()
	bin := t.TempDir()
	writeTool(t, bin, "ssh", "while [ \"$1\" != bash ]; do shift; done\nexec \"$@\"")
	conn, err := pgx.ParseConfig(testApp.config.DBDsn)
	require.NoError(t, err)

	cmd := exec.CommandContext(t.Context(),
		"../../scripts/copy_app_data.sh", "host", m.app)
	cmd.Env = append(os.Environ(),
		"PGHOST="+conn.Host, "PGPORT="+strconv.Itoa(int(conn.Port)),
		"PGPASSWORD="+conn.Password, "OLD_DB="+m.oldName, "NEW_DB="+m.newName,
		"FAMILY_DB="+m.familyName,
	)
	cmd.Env = append(cmd.Env, m.env...)
	cmd.Env = append(cmd.Env,
		"PATH="+bin+string(os.PathListSeparator)+path(cmd.Env))
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func path(env []string) string {
	found := ""
	for _, v := range env {
		if value, ok := strings.CutPrefix(v, "PATH="); ok {
			found = value
		}
	}
	return found
}

func writeTool(t *testing.T, dir, name, script string) {
	t.Helper()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700))
}

// wrapPgDump makes the script's pg_dump run this first. $REAL is the real one.
func (m *move) wrapPgDump(t *testing.T, script string) {
	t.Helper()
	found, err := exec.LookPath("pg_dump")
	require.NoError(t, err)
	dir := t.TempDir()
	writeTool(t, dir, "pg_dump", "REAL='"+found+"'\n"+script)
	m.env = []string{
		"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
}

func (m *move) mustRun(t *testing.T) string {
	t.Helper()
	out, err := m.run(t)
	require.NoError(t, err, out)
	return out
}

func column(t *testing.T, db *pgxpool.Pool, sql string) []string {
	t.Helper()
	rows, err := db.Query(t.Context(), sql)
	require.NoError(t, err)
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	return values
}

// tables lists the tables that move with the app.
func (m *move) tables(t *testing.T) []string {
	t.Helper()
	schemas := map[string]string{
		"games": "'games'", "movies": "'movies'", "feeds": "'feeds'", "books": "'books'",
		"food": "'recipes', 'mealplans', 'shoppinglist'", "learningpaths": "'learningpaths'",
		"taste": "'taste', 'podcasts'",
	}[m.app]
	also := "false"
	if m.app == "movies" || m.app == "taste" || m.app == "food" {
		also = "tablename IN ('families', 'family_members')"
	}
	return column(t, m.old, `
		SELECT schemaname || '.' || tablename FROM pg_tables
		WHERE schemaname IN (`+schemas+`) OR schemaname = 'global' AND `+also)
}

// copied tells whether anything of the app is in its own database.
func (m *move) copied(t *testing.T) bool {
	t.Helper()
	return len(column(t, m.own, `
		SELECT nspname::text FROM pg_namespace WHERE nspname IN
		('games', 'movies', 'feeds', 'books', 'learningpaths', 'taste', 'podcasts',
		'recipes', 'mealplans', 'shoppinglist', 'global')`)) > 0
}

func rowsOf(t *testing.T, db *pgxpool.Pool, table string) []string {
	t.Helper()
	return column(t, db, "SELECT r::text FROM "+table+" AS r")
}
