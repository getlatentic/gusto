//go:build !windows

package web

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/getlatentic/gusto/pkg/task"
)

// A diff.patch.part left by a Diff that stopped half way is not part of the record: the job page's file list must not show it.
func TestReview66ListingHidesHalfWrittenPatch(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"diff.patch", "diff.patch.part", "turn.patch.part"} {
		if err := os.WriteFile(filepath.Join(dir.Out(), name), []byte("diff --git a/x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := listing(dir)
	slices.Sort(got)
	if !slices.Equal(got, []string{"diff.patch"}) {
		t.Fatalf("listing = %v, want only diff.patch", got)
	}
}
