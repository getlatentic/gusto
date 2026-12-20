//go:build !windows

package task

import (
	"os"
	"testing"
)

// out/ removed by an agent that can write beside it: the runner owns the record and makes the folder again, as it does for a link or a
// file in its place.
func TestR46WriteOutMakesOutAgainWhenTheAgentRemovedIt(t *testing.T) {
	dir := Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir.Out()); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteOut("diff.patch", []byte("x")); err != nil {
		t.Fatalf("the record cannot be written: %v", err)
	}
}
