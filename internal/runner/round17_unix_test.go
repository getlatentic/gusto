//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// caseInsensitive says whether the folder's file system takes names that differ only in case for one.
func caseInsensitive(t *testing.T, folder string) bool {
	t.Helper()
	probe := filepath.Join(folder, "CaseProbe")
	must(t, os.WriteFile(probe, nil, 0o644))
	defer os.Remove(probe)
	_, err := os.Stat(filepath.Join(folder, "caseprobe"))
	return err == nil
}

// A turn that renames a file by case only, as `git mv readme.txt README.txt` does, changed the file's name in the agent's
// repository and in what a push ships. The runner's index from the snapshot keeps the old name on a file system that ignores case,
// so diff.patch records nothing.
func TestACaseOnlyRenameIsInDiffPatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	if !caseInsensitive(t, work) {
		t.Skip("the file system tells case apart")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "mv", "shared.txt", "SHARED.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "rename by case")
	must(t, runner.Diff(dir, before))
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "SHARED.txt") {
		t.Errorf("diff.patch does not record the rename to SHARED.txt:\n%q", whole)
	}
}

// A pull that renames a file by case only is the pull's. The runner's index keeps the name the snapshot saw, so the end tree holds
// the old name while what was brought holds the new one, and turn.patch shows the turn renaming the pulled file back.
func TestAPulledCaseOnlyRenameIsNotTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	if !caseInsensitive(t, work) {
		t.Skip("the file system tells case apart")
	}
	gitIn(t, upstream, "", "mv", "shared.txt", "SHARED.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "rename by case")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own := readOut(t, dir, runner.OwnPatch)
	if strings.Contains(strings.ToLower(own), "shared.txt") || !strings.Contains(own, "own.txt") {
		t.Errorf("turn.patch is wrong:\n%s", own)
	}
}

// A file larger than diff.patch holds whole that the turn replaced with a folder of the same name: diff.patch names the large file's
// deletion, and must still add what the turn wrote in the folder. Putting the large file back in the end tree to leave its contents
// out replaces the folder's files, as update-index does, and they are in no patch.
func TestAFolderReplacingALargeFileIsInDiffPatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	large, err := os.Create(filepath.Join(work, "data"))
	must(t, err)
	must(t, large.Truncate(257<<20))
	must(t, large.Close())
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Remove(filepath.Join(work, "data")))
	must(t, os.MkdirAll(filepath.Join(work, "data"), 0o755))
	write(t, filepath.Join(work, "data", "readme.txt"), "the agent's own\n")
	must(t, runner.Diff(dir, before))
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "data/readme.txt") {
		t.Errorf("diff.patch lacks the turn's data/readme.txt:\n%s", whole)
	}
}

// The agent's git writes its HEAD log with its own clock, which in a box is not the runner's: a microVM resumed from a snapshot runs
// behind. Start.At is the runner's clock, so a box a few minutes behind has every entry of the turn's HEAD log read as older than the
// turn and passed over. The agent's own commit, pushed and fetched back, then has nothing saying the agent made it, counts as
// brought, and is missing from turn.patch.
func TestABoxClockBehindHidesTheAgentsPushedCommit(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	behind := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	gitIn(t, work, behind, "add", "own.txt")
	gitIn(t, work, behind, "commit", "--quiet", "-m", "mine")
	gitIn(t, work, behind, "push", "--quiet", "origin", "HEAD:agent-work")
	upstreamMoves(t, upstream)
	gitIn(t, work, behind, "pull", "--quiet", "--no-rebase", "--no-edit")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil || !strings.Contains(own, "own.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch is wrong (%v):\n%s", err, own)
	}
}

// A folder the snapshot left out at the turn's start, here for a .gitignore larger than git is let read, and staged at its end once
// the file shrank, is in diff.patch as files the turn created, though they were there all along: Start keeps nothing of what was left
// out, and unstaged.json names only what the end left out, so the record does not say so.
func TestAFolderLeftOutAtTheStartIsNotTheTurnsNewFiles(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.MkdirAll(filepath.Join(work, "gen"), 0o755))
	write(t, filepath.Join(work, "gen", "a.txt"), "there before the turn\n")
	write(t, filepath.Join(work, "gen", ".gitignore"), strings.Repeat("# generated\n", 500_000))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "gen", ".gitignore"), "*.o\n")
	must(t, runner.Diff(dir, before))
	whole := readOut(t, dir, "diff.patch")
	if strings.Contains(whole, "+there before the turn") && !unstagedNames(t, dir, "gen") {
		t.Errorf("diff.patch says the turn created gen/a.txt, which was there before it, and the record does not say why:\n%s", whole)
	}
}
