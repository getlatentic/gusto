package usage_test

import (
	"os"
	"testing"

	"github.com/getlatentic/gusto/internal/usage"
)

// The release before the error column reads schema version 2, so going back to it must leave the index at 2 with its calls,
// and coming forward again must add the column back.
func TestTheIndexGoesBackToTheReleaseBeforeTheErrorColumnAndForwardAgain(t *testing.T) {
	places := map[string]func(t *testing.T) string{"sqlite": func(*testing.T) string { return "" }}
	if os.Getenv(postgresEnv) != "" {
		places["postgres"] = func(t *testing.T) string { return freshSchemaURL(t) }
	}
	for name, urlOf := range places {
		t.Run(name, func(t *testing.T) {
			url, dir := urlOf(t), t.TempDir()
			s, err := usage.Open(ctx, url, dir)
			if err != nil {
				t.Fatal(err)
			}
			failed := callRow("t", 0, "s", 1)
			failed.Status, failed.Error = 0, "connection refused"
			add(t, s, failed)
			s.Close()
			if err := usage.Rollback(ctx, url, dir, 2); err != nil {
				t.Fatal(err)
			}
			if current, _, err := usage.Version(ctx, url, dir); err != nil || current != 2 {
				t.Fatalf("version after going back = %d %v", current, err)
			}
			again, err := usage.Open(ctx, url, dir)
			if err != nil {
				t.Fatal(err)
			}
			defer again.Close()
			rows, _, err := again.Recent(ctx, usage.Filter{}, usage.Page{})
			if err != nil || len(rows) != 1 || rows[0].Error != "" || rows[0].Task != "t" {
				t.Fatalf("after going back and forward: %+v %v", rows, err)
			}
		})
	}
}
