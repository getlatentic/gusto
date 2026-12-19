package dbkit

import (
	"context"
	"fmt"
)

// noneConnected refuses while a program whose connections give Postgres the application name app is connected to the database, as
// a running server is. Postgres keeps at most 63 bytes of the name.
func noneConnected(ctx context.Context, db *DB, app string) error {
	var held int
	err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND application_name = left(?, 63)`, app).Scan(&held)
	if err != nil {
		return fmt.Errorf("dbkit: cannot see who else uses the database: %w", err)
	}
	if held > 0 {
		return fmt.Errorf("dbkit: %d connections from a running gusto use the database; stop every server that uses it, then try again", held)
	}
	return nil
}
