//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// The turn pulls nothing: the agent commits, pushes, and expires its reflogs, as a cleanup before gc does. keptBrought takes every
// commit a remote-tracking ref reaches that the HEAD logs do not say the agent made as brought, so the agent's own pushed commit
// is merged into the base and turn.patch is empty, though diff.patch holds own.txt.
func TestAPushedCommitWhoseReflogExpiredStaysTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	gitIn(t, upstream, "", "config", "receive.denyCurrentBranch", "ignore")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	gitIn(t, work, "", "add", "own.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "own")
	gitIn(t, work, "", "push", "--quiet", "origin", "main")
	gitIn(t, work, "", "reflog", "expire", "--expire=now", "--all")
	must(t, runner.Diff(dir, before))
	if data, err := os.ReadFile(dir.OutFile(runner.OwnPatch)); err == nil && !strings.Contains(string(data), "own.txt") {
		t.Errorf("turn.patch hides the agent's commit:\n%s", data)
	}
}

// Many paths git refuses in one folder are left out by the folder, so staging stays quick and the turn keeps its record.
func TestManyLeftOutNamesDoNotLoseTheRecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	before, err := runner.Snapshot(dir)
	must(t, err)
	refused := filepath.Join(dir.WorkingFolder(), "a", "b")
	must(t, os.MkdirAll(refused, 0o755))
	for i := range 2000 {
		name := ".git"
		for bit := range 12 {
			name += map[bool]string{false: ".", true: " "}[i>>bit&1 == 1]
		}
		must(t, os.WriteFile(filepath.Join(refused, name), nil, 0o644))
	}
	write(t, filepath.Join(dir.WorkingFolder(), "own.txt"), "mine\n")
	started := time.Now()
	must(t, runner.Diff(dir, before))
	if took := time.Since(started); took > time.Minute {
		t.Errorf("staging took %v", took)
	}
	if !strings.Contains(readOut(t, dir, "diff.patch"), "own.txt") {
		t.Error("diff.patch lacks own.txt")
	}
	if left := readOut(t, dir, runner.UnstagedList); !strings.Contains(left, `"a/b"`) {
		t.Errorf("unstaged.json does not name the folder left out: %s", left)
	}
}

// An earlier turn's pull stopped at a conflict and left MERGE_HEAD. This turn pulls nothing; it edits the conflicted file.
// writeOwnPatch counts MERGE_HEAD as a merge of this turn, merges its commit into the start, finds the conflict the start already
// holds, and takes the file as the turn ends: this turn's whole edit is hidden from turn.patch.
func TestAConflictAnEarlierTurnLeftIsResolvedByThisTurn(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, upstream)
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\nfour from the earlier turn\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "earlier turn")
	cmd := exec.Command("git", "-C", work, "-c", "user.name=x", "-c", "user.email=x@example.com", "pull", "--quiet", "--no-rebase", "--no-edit")
	_ = cmd.Run()
	if _, err := os.Stat(filepath.Join(work, ".git", "MERGE_HEAD")); err != nil {
		t.Fatal("the earlier pull did not stop at a conflict")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\nresolved by this turn\n")
	must(t, runner.Diff(dir, before))
	if data, err := os.ReadFile(dir.OutFile(runner.OwnPatch)); err == nil && !strings.Contains(string(data), "resolved by this turn") {
		t.Errorf("turn.patch hides this turn's edit:\n%s\ndiff.patch:\n%s", data, readOut(t, dir, "diff.patch"))
	}
}

// The agent fetches a branch and cherry-picks its commit (a pick, which the HEAD log marks as made by the agent, not a pull or
// merge). squashedIn takes the fetched commit as squash-merged and so brought, and fix.txt is missing from turn.patch.
func TestACherryPickedFetchedCommitIsTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	gitIn(t, upstream, "", "checkout", "--quiet", "-b", "fix")
	write(t, filepath.Join(upstream, "fix.txt"), "the fix\n")
	gitIn(t, upstream, "", "add", "fix.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "fix")
	gitIn(t, upstream, "", "checkout", "--quiet", "main")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "fetch", "--quiet", "origin", "fix")
	gitIn(t, work, "", "cherry-pick", "FETCH_HEAD")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	if data, err := os.ReadFile(dir.OutFile(runner.OwnPatch)); err == nil && !strings.Contains(string(data), "fix.txt") {
		t.Errorf("turn.patch hides the cherry-pick:\n%s", data)
	}
}

// The agent fetches (FETCH_HEAD then lists every remote branch) and commits, by itself, the change an unmerged remote branch also
// makes. Nothing is pulled or merged, but squashedIn finds that merging that branch into HEAD changes nothing, takes it as a
// squash merge, and the agent's commit vanishes from turn.patch.
func TestACommitMatchingAnUnmergedFetchedBranchStaysTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	gitIn(t, upstream, "", "checkout", "--quiet", "-b", "other")
	write(t, filepath.Join(upstream, "shared.txt"), "one\nTWO\nthree\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-am", "other")
	gitIn(t, upstream, "", "checkout", "--quiet", "main")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "fetch", "--quiet")
	write(t, filepath.Join(work, "shared.txt"), "one\nTWO\nthree\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "mine")
	must(t, runner.Diff(dir, before))
	if data, err := os.ReadFile(dir.OutFile(runner.OwnPatch)); err == nil && !strings.Contains(string(data), "TWO") {
		t.Errorf("turn.patch hides the agent's commit:\n%s", data)
	}
}
