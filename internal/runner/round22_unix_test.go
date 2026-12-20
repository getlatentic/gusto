//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// The turn pulls a commit that adds dist/app.js and dist/keep.js, both committed though .gitignore ignores dist/, then removes
// dist/app.js with git rm and commits the removal. The deletion is the turn's own committed change; withoutIgnored takes the file
// out of the base because the folder ignores it and the turn did not find it, so turn.patch is empty.
func TestATurnsCommittedRemovalOfAPulledIgnoredFileIsShown(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamCommits(t, upstream, "2026-01-02T00:00:00Z",
		map[string]string{".gitignore": "dist/\n", "dist/app.js": "built\n", "dist/keep.js": "kept\n"})
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "rm", "--quiet", "dist/app.js")
	gitIn(t, work, "", "commit", "--quiet", "-m", "drop the build")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err == nil && !strings.Contains(string(own), "dist/app.js") {
		t.Errorf("turn.patch hides the turn's committed removal of dist/app.js:\n%s", own)
	}
}

// The turn commits own.txt and pushes it as a branch; upstream merges that branch with a merge commit, as a pull request is merged,
// and the turn pulls main, which fast-forwards. The merge commit is brought and has the turn's commit as its second parent, so
// broughtTips picks each brought commit, and withPicked takes the merge in as its change from its first parent: the turn's own
// commit. The base then holds own.txt, and turn.patch hides the turn's work.
func TestAnUpstreamMergeOfTheTurnsPushedBranchKeepsTheTurnsWork(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	gitIn(t, work, "", "add", "own.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "own")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:feature")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "2026-01-03T00:00:00Z", "merge", "--quiet", "--no-ff", "--no-edit", "feature")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only", "origin", "main")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err == nil && (!strings.Contains(string(own), "own.txt") || strings.Contains(string(own), "pulled.txt")) {
		t.Errorf("turn.patch should hold own.txt and not pulled.txt:\n%s\ndiff.patch:\n%s", own, readOut(t, dir, "diff.patch"))
	}
}
