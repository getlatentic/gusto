package main

import (
	"context"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/datadir"
	"github.com/getlatentic/gusto/internal/taskindex"
	"github.com/getlatentic/gusto/internal/usage"
)

// A release reads an index only up to the schema it knows, so a rollback to it takes the index there too.
func TestDataRollbackTakesTheIndexesToTheSchemaTheReleaseKnows(t *testing.T) {
	installed(t)
	stores := fromEnv(t).stores
	if err := ready(stores); err != nil {
		t.Fatal(err)
	}
	where := indexesOf(stores)
	store, err := where.openUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if code := dataRollback([]string{"-to", "v0.1.1"}); code != 0 {
		t.Fatalf("rolling back to v0.1.1 gave %d", code)
	}
	release, _ := datadir.Named("v0.1.1")
	if current, _, err := usage.Version(context.Background(), where.url, where.dataDir()); err != nil || current != release.Indexes[datadir.UsageIndex] {
		t.Errorf("the usage index is at %d after the rollback (%v), and v0.1.1 reads %d", current, err, release.Indexes[datadir.UsageIndex])
	}
}

// No release can be listed as reading an index past the schema this one knows, or a rollback to it would be a step forward.
func TestEveryReleaseReadsAnIndexNoNewerThanThisOne(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	_, usageLatest, err := usage.Version(ctx, "", dir)
	if err != nil {
		t.Fatal(err)
	}
	_, taskLatest, err := taskindex.Version(ctx, "", dir)
	if err != nil {
		t.Fatal(err)
	}
	latest := map[datadir.Index]int{datadir.UsageIndex: usageLatest, datadir.TaskIndex: taskLatest}
	for _, release := range datadir.Releases {
		for index, version := range release.Indexes {
			if version > latest[index] {
				t.Errorf("%s reads the %s index at %d, and this release knows %d", release.Name, index, version, latest[index])
			}
		}
	}
}

func TestDataRollbackWaitsForEveryServerOnTheDataToStop(t *testing.T) {
	installed(t)
	stores := fromEnv(t).stores
	if err := ready(stores); err != nil {
		t.Fatal(err)
	}
	serving, err := holdServing(stores)
	if err != nil {
		t.Fatal(err)
	}
	if code := dataRollback([]string{"-to", "v0.1.1"}); code == 0 {
		t.Fatal("a rollback went ahead under a running server")
	}
	alone, err := holdForRollback(stores)
	if err == nil {
		alone.Release()
		t.Fatal("a rollback held the data a server holds")
	}
	serving.Release()
	alone, err = holdForRollback(stores)
	if err != nil {
		t.Fatalf("with the server stopped: %v", err)
	}
	if _, err := holdServing(stores); err == nil || !strings.Contains(err.Error(), "rollback is changing") {
		t.Errorf("a server started during a rollback said %v", err)
	}
	alone.Release()
}
