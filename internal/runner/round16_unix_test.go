//go:build !windows

package runner_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// A turn that deletes most of a large folder still has a record: diff.patch lists every deletion.
func TestDeletingALargeFolderKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	const files = 101_000
	for i := range files {
		folder := filepath.Join(work, "many", fmt.Sprintf("%03d", i/1000))
		if i%1000 == 0 {
			must(t, os.MkdirAll(folder, 0o755))
		}
		must(t, os.WriteFile(filepath.Join(folder, fmt.Sprintf("f%d", i)), nil, 0o644))
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.RemoveAll(filepath.Join(work, "many")))
	if err := runner.Diff(dir, before); err != nil {
		msg := err.Error()
		t.Fatalf("Diff failed, so the turn has no record: %.300s", msg)
	}
	if patch := readOut(t, dir, "diff.patch"); strings.Count(patch, "deleted file mode") < files {
		t.Errorf("diff.patch lists %d deletions, want %d", strings.Count(patch, "deleted file mode"), files)
	}
}

// A FIFO the agent leaves as the working folder's top .gitignore must not cost the turn its record.
func TestTopIgnoreFifoKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, mkfifo(filepath.Join(work, ".gitignore")))
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
	// Git reads the top .gitignore whatever it is told to leave out, and would wait on it, so nothing of the folder is staged; the
	// record is kept, and says so.
	data, err := os.ReadFile(dir.OutFile(runner.UnstagedList))
	must(t, err)
	var left runner.Unstaged
	must(t, json.Unmarshal(data, &left))
	if !left.All || len(left.Paths) != 1 || left.Paths[0] != ".gitignore" {
		t.Errorf("the record does not say the folder went unrecorded because of .gitignore: %s", data)
	}
}

// A plain top .gitattributes larger than the runner lets git read must not cost the turn its record either.
func TestLargeTopAttributesKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	write(t, filepath.Join(work, ".gitattributes"), strings.Repeat("*.txt text\n", 500_000))
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
	if !strings.Contains(readOut(t, dir, "diff.patch"), "own.txt") {
		t.Error("diff.patch does not hold the agent's own file")
	}
}

// The runner's HOME is the agent's. A FIFO the agent leaves as its ~/.gitconfig must not hold the snapshot: the runner reads
// core.autocrlf from the home's configuration when the repository's sets none.
func TestHomeGitconfigFifoDoesNotHoldTheDiff(t *testing.T) {
	_, dir := upstreamAndClone(t)
	before, err := runner.Snapshot(dir)
	must(t, err)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	fifo := filepath.Join(home, ".gitconfig")
	must(t, mkfifo(fifo))
	write(t, filepath.Join(dir.WorkingFolder(), "own.txt"), "mine\n")
	heldBy(t, fifo, 20*time.Second, func() error { return runner.Diff(dir, before) })
}

// A turn that pulls and then moves its branch back with a mixed reset keeps the pulled files in its folder, uncommitted. They were
// changed by the pull, not written by the turn, yet with the head back where it began no turn.patch is written, so the reader sees
// diff.patch, pull and all, as the turn's.
func TestAPullUndoneByAMixedResetIsStillThePulls(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	work := dir.WorkingFolder()
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "reset", "--quiet", "HEAD~1")
	write(t, filepath.Join(work, "own.txt"), "x\n")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s, so diff.patch, with pulled.txt, is shown as the turn's: %v", runner.OwnPatch, err)
	}
	if strings.Contains(string(own), "pulled.txt") || !strings.Contains(string(own), "own.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// A pull thrown away with a hard reset leaves the folder as the turn found it, so the turn's own patch holds only the turn's file.
func TestAPullThrownAwayByAHardResetIsNotTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	work := dir.WorkingFolder()
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "reset", "--quiet", "--hard", "HEAD@{1}")
	write(t, filepath.Join(work, "own.txt"), "x\n")
	must(t, runner.Diff(dir, before))
	own, _ := readMaybe(dir.OutFile(runner.OwnPatch))
	whole := readOut(t, dir, "diff.patch")
	for _, patch := range []string{own, whole} {
		if strings.Contains(patch, "pulled.txt") || strings.Contains(patch, "shared.txt") || strings.Contains(patch, "gone.txt") {
			t.Errorf("a patch shows what the reset threw away:\n%s", patch)
		}
	}
	if own != "" && !strings.Contains(own, "own.txt") {
		t.Errorf("turn.patch leaves out the turn's file:\n%s", own)
	}
}
