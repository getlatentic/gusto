package dbkit_test

import (
	"os"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/dbkit"
	"github.com/getlatentic/gusto/internal/dbkit/dbkittest"
)

// colours is widgets with a third migration that adds a column, which can be undone, while the index of the second cannot.
func colours() dbkit.Migrations {
	return widgets(map[string]string{
		"m/sqlite/0003_colour.sql":        `ALTER TABLE widgets ADD COLUMN colour TEXT NOT NULL DEFAULT '';`,
		"m/postgres/0003_colour.sql":      `ALTER TABLE widgets ADD COLUMN colour TEXT NOT NULL DEFAULT '';`,
		"m/sqlite/0003_colour.down.sql":   `ALTER TABLE widgets DROP COLUMN colour;`,
		"m/postgres/0003_colour.down.sql": `ALTER TABLE widgets DROP COLUMN colour;`,
	})
}

// eachTarget runs body on an SQLite file in a fresh directory, and on a fresh Postgres schema when a server is named.
func eachTarget(t *testing.T, body func(t *testing.T, url, dir string)) {
	t.Run("sqlite", func(t *testing.T) { body(t, "", t.TempDir()) })
	t.Run("postgres", func(t *testing.T) {
		if os.Getenv(dbkittest.PostgresEnv) == "" {
			t.Skip(dbkittest.PostgresEnv + " is not set")
		}
		body(t, dbkittest.PostgresURL(t), t.TempDir())
	})
}

func colouredAt(t *testing.T, url, dir string, m dbkit.Migrations) {
	t.Helper()
	db, err := dbkit.Open(ctx, url, dir, "w.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := dbkit.Migrate(ctx, db, m); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO widgets (id, name, colour) VALUES (1, 'kept', 'red')`); err != nil {
		t.Fatal(err)
	}
}

func TestRollbackUndoesTheNewerVersionsAndKeepsTheRows(t *testing.T) {
	eachTarget(t, func(t *testing.T, url, dir string) {
		m := colours()
		colouredAt(t, url, dir, m)
		if err := dbkit.CanRollback(ctx, url, dir, "w.db", m, 2); err != nil {
			t.Fatal(err)
		}
		if err := dbkit.Rollback(ctx, url, dir, "w.db", m, 2); err != nil {
			t.Fatal(err)
		}
		if current, _, err := dbkit.Version(ctx, url, dir, "w.db", m); err != nil || current != 2 {
			t.Fatalf("version after the rollback = %d %v", current, err)
		}
		db, err := dbkit.Open(ctx, url, dir, "w.db")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var name string
		if err := db.QueryRowContext(ctx, `SELECT name FROM widgets WHERE id = 1`).Scan(&name); err != nil || name != "kept" {
			t.Fatalf("the row read back as %q %v", name, err)
		}
		if err := dbkit.Migrate(ctx, db, m); err != nil {
			t.Fatalf("the newer release could not take it forward again: %v", err)
		}
		if got := versionOf(t, db, "widget_migrations"); got != 3 {
			t.Errorf("version after migrating again = %d", got)
		}
	})
}

func TestRollbackPastAMigrationThatCannotBeUndoneChangesNothing(t *testing.T) {
	eachTarget(t, func(t *testing.T, url, dir string) {
		m := colours()
		colouredAt(t, url, dir, m)
		err := dbkit.Rollback(ctx, url, dir, "w.db", m, 1)
		if err == nil || !strings.Contains(err.Error(), "0002_index.sql cannot be undone") {
			t.Fatalf("rolling back past the index gave %v", err)
		}
		if current, _, _ := dbkit.Version(ctx, url, dir, "w.db", m); current != 3 {
			t.Errorf("a refused rollback left version %d", current)
		}
	})
}

func TestRollbackLeavesADatabaseAlreadyThereOrNotMadeYet(t *testing.T) {
	dir := t.TempDir()
	if err := dbkit.Rollback(ctx, "", dir, "w.db", colours(), 1); err != nil {
		t.Fatalf("a database never made: %v", err)
	}
	if _, err := os.Stat(dir + "/w.db"); !os.IsNotExist(err) {
		t.Error("a rollback made the file")
	}
	colouredAt(t, "", dir, colours())
	if err := dbkit.Rollback(ctx, "", dir, "w.db", colours(), 3); err != nil {
		t.Fatalf("a database at the version asked for: %v", err)
	}
}

func TestRollbackRefusesADatabaseNewerThanItKnows(t *testing.T) {
	dir := t.TempDir()
	colouredAt(t, "", dir, colours())
	if err := dbkit.Rollback(ctx, "", dir, "w.db", widgets(nil), 1); err == nil || !strings.Contains(err.Error(), "newer than this gusto knows") {
		t.Fatalf("an older program took back a newer database: %v", err)
	}
}

func TestRollbackRefusesWhileAServerIsConnected(t *testing.T) {
	if os.Getenv(dbkittest.PostgresEnv) == "" {
		t.Skip(dbkittest.PostgresEnv + " is not set")
	}
	url, dir, m := dbkittest.PostgresURL(t), t.TempDir(), colours()
	colouredAt(t, url, dir, m)
	server, err := dbkit.Open(ctx, url, dir, "w.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Reader().PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	for name, try := range map[string]func() error{
		"Rollback":    func() error { return dbkit.Rollback(ctx, url, dir, "w.db", m, 2) },
		"CanRollback": func() error { return dbkit.CanRollback(ctx, url, dir, "w.db", m, 2) },
	} {
		if err := try(); err == nil || !strings.Contains(err.Error(), "stop every server") {
			t.Errorf("%s with a server connected said %v", name, err)
		}
	}
	server.Close()
	if err := dbkit.Rollback(ctx, url, dir, "w.db", m, 2); err != nil {
		t.Fatalf("the rollback once the server stopped said %v", err)
	}
}
