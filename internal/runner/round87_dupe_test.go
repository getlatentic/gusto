//go:build !windows

package runner_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// A folder git is kept out of, left as it was by the turn, is one path in unstaged.json, counted once.
func TestReview87UnstagedListNamesAnUnreadableFolderOnce(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every folder")
	}
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	locked := filepath.Join(work, "locked")
	must(t, os.MkdirAll(locked, 0o755))
	write(t, filepath.Join(locked, "x.txt"), "x\n")
	must(t, os.Chmod(locked, 0))
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "AGENT-1\n")
	must(t, runner.Diff(dir, before))
	raw, err := os.ReadFile(dir.OutFile(runner.UnstagedList))
	must(t, err)
	var list runner.Unstaged
	must(t, json.Unmarshal(raw, &list))
	if len(list.Paths) != 1 || list.Count != 1 {
		t.Fatalf("one folder left out, unstaged.json says: %s", raw)
	}
}
