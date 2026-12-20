package dbkit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

// downSuffix ends the file that undoes a migration: 0003_name.down.sql undoes 0003_name.sql.
const downSuffix = ".down.sql"

// Rollback takes a database back to schema version to, so that an older release that knows only that far can open it. It
// undoes the versions above to, the newest first, each in its own transaction that runs its down migration and takes its row
// out of the version table. It first checks that every one of them can be undone and changes nothing if one cannot. A
// database at to or below, or one that does not exist yet, is left as it is.
func Rollback(ctx context.Context, databaseURL, dir, file string, m Migrations, to int) error {
	return withExisting(ctx, databaseURL, dir, file, func(db *DB) error {
		downs, err := downsTo(ctx, db, m, to)
		if err != nil {
			return err
		}
		for _, down := range downs {
			if err := db.InTx(ctx, func(tx Tx) error { return undoOne(ctx, db, tx, m, down) }); err != nil {
				return err
			}
		}
		return nil
	})
}

// CanRollback says whether Rollback could take the database back to to, without changing it.
func CanRollback(ctx context.Context, databaseURL, dir, file string, m Migrations, to int) error {
	return withExisting(ctx, databaseURL, dir, file, func(db *DB) error {
		_, err := downsTo(ctx, db, m, to)
		return err
	})
}

// withExisting runs fn on the database, and does nothing for an SQLite file that is not there, which no release has made yet.
func withExisting(ctx context.Context, databaseURL, dir, file string, fn func(*DB) error) error {
	t, err := parseTarget(databaseURL, dir, file)
	if err != nil {
		return err
	}
	if t.dialect == SQLite {
		if _, statErr := os.Stat(t.path); errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
	}
	var users string
	if t.dialect == Postgres {
		users = t.pg.RuntimeParams["application_name"]
		t.pg.RuntimeParams["application_name"] = "rollback " + users
	}
	db, err := connect(ctx, t)
	if err != nil {
		return t.redact(err)
	}
	defer db.Close()
	if users != "" {
		if err := noneConnected(ctx, db, users); err != nil {
			return t.redact(err)
		}
	}
	return t.redact(fn(db))
}

// downsTo are the down migrations that take the database from where it is to version to, the newest first. Each version above
// to must be one this program knows, applied under the name it knows, and have a down migration.
func downsTo(ctx context.Context, db *DB, m Migrations, to int) ([]migration, error) {
	ms, err := m.load(db.dialect)
	if err != nil {
		return nil, err
	}
	applied, err := appliedVersions(ctx, db, db.dialect, m.Table)
	if err != nil {
		return nil, fmt.Errorf("%s: read schema version: %w", m.Scope, err)
	}
	for version := range applied {
		if version > ms[len(ms)-1].version {
			return nil, fmt.Errorf("%s: the database is at schema version %d, newer than this gusto knows (%d), so it cannot take it back",
				m.Scope, version, ms[len(ms)-1].version)
		}
	}
	var downs []migration
	for i := len(ms) - 1; i >= 0 && ms[i].version > to; i-- {
		name, had := applied[ms[i].version]
		if !had {
			continue
		}
		down, err := m.downOf(db.dialect, ms[i], name)
		if err != nil {
			return nil, err
		}
		downs = append(downs, down)
	}
	return downs, nil
}

// downOf is the migration that undoes up, which the database had under the name had.
func (m Migrations) downOf(d Dialect, up migration, had string) (migration, error) {
	if had != up.name {
		return migration{}, fmt.Errorf("%s: the database had %s as migration %d, and this gusto's is %s; nothing has been changed",
			m.Scope, had, up.version, up.name)
	}
	name := strings.TrimSuffix(up.name, ".sql") + downSuffix
	body, err := fs.ReadFile(m.FS, path.Join(m.Dir, string(d), name))
	if errors.Is(err, fs.ErrNotExist) {
		return migration{}, fmt.Errorf("%s: migration %s cannot be undone; nothing has been changed", m.Scope, up.name)
	}
	if err != nil {
		return migration{}, fmt.Errorf("%s: read migration %s: %w", m.Scope, name, err)
	}
	return migration{version: up.version, name: name, sql: string(body)}, nil
}

func undoOne(ctx context.Context, db *DB, tx Tx, m Migrations, down migration) error {
	if err := db.lock(ctx, tx, "migrate:"+m.Scope); err != nil {
		return fmt.Errorf("%s: roll back: %w", m.Scope, err)
	}
	if _, err := tx.ExecContext(ctx, down.sql); err != nil {
		return fmt.Errorf("%s: migration %s: %w", m.Scope, down.name, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+m.Table+` WHERE version = ?`, down.version); err != nil {
		return fmt.Errorf("%s: migration %s: %w", m.Scope, down.name, err)
	}
	return nil
}
