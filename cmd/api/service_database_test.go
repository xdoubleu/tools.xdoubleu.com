package main

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/kit/api/logging"
)

const (
	serviceDBPassword     = "abcdefghijklmnopqrstuvwxyz"
	insufficientPrivilege = "42501"
)

// TestServiceDatabase_AppSwitchesToItsOwnUser: a database the admin created and
// migrated is handed to its own user, which can then do all the app needs and
// nothing outside it.
func TestServiceDatabase_AppSwitchesToItsOwnUser(t *testing.T) {
	ctx := context.Background()
	app, database := serviceDBNames(t)
	other, _ := serviceDBNames(t)
	_, err := testApp.db.Exec(ctx, "CREATE DATABASE "+database)
	require.NoError(t, err)
	admin := serviceDBPool(t, "", database)
	migrateServiceDB(t, admin)
	_, err = admin.Exec(ctx, `
		CREATE SCHEMA extra;
		CREATE TYPE extra.kind AS ENUM ('a');
		CREATE DOMAIN extra.short AS text;
		CREATE SEQUENCE extra.loose;
		CREATE TABLE extra.numbered (id serial PRIMARY KEY, kind extra.kind);
		CREATE VIEW extra.seen AS SELECT id FROM extra.numbered;
		CREATE MATERIALIZED VIEW extra.kept AS SELECT id FROM extra.numbered;
		CREATE FUNCTION extra.one() RETURNS int LANGUAGE sql AS 'SELECT 1';
		CREATE EXTENSION citext SCHEMA extra;
		INSERT INTO extra.numbered (kind) VALUES ('a');`)
	require.NoError(t, err)

	ensureServiceDB(t, app, database)
	ensureServiceDB(t, other, other)

	own := serviceDBPool(t, app, database)
	assert.Empty(t, adminOwned(t, admin))
	migrateServiceDB(t, own)
	_, err = own.Exec(ctx, `
		INSERT INTO extra.numbered (kind) VALUES ('a');
		ALTER TABLE extra.numbered ADD COLUMN note extra.short;
		REFRESH MATERIALIZED VIEW extra.kept;
		DROP SCHEMA extra CASCADE;`)
	require.NoError(t, err)

	var privileged bool
	require.NoError(t, own.QueryRow(ctx, `
		SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls
		FROM pg_roles WHERE rolname = current_user`).Scan(&privileged))
	assert.False(t, privileged)
	requireNoConnect(t, app, other)
	requireNoConnect(t, other, database)

	// Going back: the admin can still run and migrate the app. What it creates
	// meanwhile moves at the next deploy.
	migrateServiceDB(t, admin)
	_, err = admin.Exec(ctx, `CREATE TABLE global.made_after_going_back (id int)`)
	require.NoError(t, err)
	assert.Equal(t, []string{"made_after_going_back"}, adminOwned(t, admin))
	ensureServiceDB(t, app, database)
	assert.Empty(t, adminOwned(t, admin))
}

// TestServiceDatabase_MigratesFromNothing: no migration needs the admin.
func TestServiceDatabase_MigratesFromNothing(t *testing.T) {
	app, database := serviceDBNames(t)
	ensureServiceDB(t, app, database)
	migrateServiceDB(t, serviceDBPool(t, app, database))
}

// TestServiceDatabase_RefusesBadInput: a missing secret stops the deploy before
// anything changes.
func TestServiceDatabase_RefusesBadInput(t *testing.T) {
	for name, args := range map[string][]string{
		"no password":  {"", "tools"},
		"unsafe":       {serviceDBPassword + "@'", "tools"},
		"bad name":     {serviceDBPassword, "tools; drop"},
		"bad database": {serviceDBPassword, "tools", "x y"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := runEnsureServiceDB(t, args[0], args[1:]...)
			require.Error(t, err, out)
		})
	}
}

// serviceDBNames returns a user and a database that go when the test ends.
func serviceDBNames(t *testing.T) (string, string) {
	t.Helper()
	// The script takes only lowercase letters and underscores.
	id := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r - '0' + 'g'
		}
		return r
	}, strings.ReplaceAll(uuid.NewString(), "-", ""))
	user, database := "svc_"+id, "svc_db_"+id
	t.Cleanup(func() {
		ctx := context.Background()
		for _, sql := range []string{
			"DROP DATABASE IF EXISTS " + database + " WITH (FORCE)",
			"DROP DATABASE IF EXISTS " + user + " WITH (FORCE)",
			"DROP ROLE IF EXISTS " + user,
		} {
			_, err := testApp.db.Exec(ctx, sql)
			assert.NoError(t, err)
		}
	})
	return user, database
}

func serviceDBURL(t *testing.T, user, database string) string {
	t.Helper()
	dsn, err := url.Parse(testApp.config.DBDsn)
	require.NoError(t, err)
	if user != "" {
		dsn.User = url.UserPassword(user, serviceDBPassword)
	}
	dsn.Path = "/" + database
	return dsn.String()
}

// serviceDBPool signs in as user, or as the admin when user is empty.
func serviceDBPool(t *testing.T, user, database string) *pgxpool.Pool {
	t.Helper()
	db, err := newDBPool(logging.NewNopLogger(), serviceDBURL(t, user, database), 4)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	return db
}

func migrateServiceDB(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	app := NewApplication(
		context.Background(), logging.NewNopLogger(), testApp.config, db,
	)
	require.NoError(t, app.ApplyMigrations(db))
	require.Empty(t, app.disabledApps.Names())
}

func ensureServiceDB(t *testing.T, name, database string) {
	t.Helper()
	out, err := runEnsureServiceDB(t, serviceDBPassword, name, database)
	require.NoError(t, err, out)
}

// runEnsureServiceDB runs the deploy's script against the test Postgres: a
// stand-in for ssh runs the psql it would start in the server's container.
func runEnsureServiceDB(t *testing.T, password string, args ...string) (string, error) {
	t.Helper()
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "ssh"), []byte(
		"#!/bin/sh\nwhile [ \"$1\" != psql ]; do shift; done\nexec \"$@\"\n",
	), 0o700))
	conn, err := pgx.ParseConfig(testApp.config.DBDsn)
	require.NoError(t, err)

	cmd := exec.CommandContext(
		t.Context(),
		"../../scripts/ensure_service_database.sh",
		append([]string{"host"}, args...)...,
	)
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"PGHOST="+conn.Host, "PGPASSWORD="+conn.Password, "PGDATABASE=postgres",
		"DB_PASSWORD="+password,
	)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// adminOwned lists what the admin still owns, apart from extensions.
func adminOwned(t *testing.T, db *pgxpool.Pool) []string {
	t.Helper()
	rows, err := db.Query(context.Background(), `
		WITH owned (oid, name, namespace) AS (
			SELECT oid, nspname, oid FROM pg_namespace WHERE nspowner = 10
			UNION ALL
			SELECT oid, relname, relnamespace FROM pg_class
			WHERE relowner = 10 AND relkind NOT IN ('i', 'I', 't')
			UNION ALL
			SELECT oid, proname, pronamespace FROM pg_proc WHERE proowner = 10
			UNION ALL
			SELECT oid, typname, typnamespace FROM pg_type
			WHERE typowner = 10 AND typtype IN ('d', 'e', 'r')
		)
		SELECT o.name FROM owned o JOIN pg_namespace n ON n.oid = o.namespace
		WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
			AND NOT EXISTS (
				SELECT FROM pg_depend d WHERE d.objid = o.oid AND d.deptype = 'e'
			)`)
	require.NoError(t, err)
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	return names
}

func requireNoConnect(t *testing.T, user, database string) {
	t.Helper()
	_, err := pgx.Connect(context.Background(), serviceDBURL(t, user, database))
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, insufficientPrivilege, pgErr.Code)
}
