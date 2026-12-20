//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// One line of .gitattributes the agent writes makes the runner's `git add` die, so Diff fails and the run keeps no record at all.
func TestAWorkingTreeEncodingAttributeDoesNotFailTheDiff(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, ".gitattributes"), "* working-tree-encoding=UTF-16\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "own.txt") {
		t.Errorf("diff.patch lacks the agent's file:\n%s", whole)
	}
}

// A file the agent's repository tracks but .gitignore matches (committed with add -f) is edited by the agent; the edit is the
// agent's own change and ships with a push, yet neither patch records it.
func TestAnEditToATrackedIgnoredFileIsRecorded(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	write(t, filepath.Join(upstream, ".gitignore"), "settings.local\n")
	write(t, filepath.Join(upstream, "settings.local"), "debug = false\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-f", ".gitignore", "settings.local")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "settings")
	work := dir.WorkingFolder()
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "settings.local"), "debug = true\n")
	must(t, runner.Diff(dir, before))
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "+debug = true") {
		t.Errorf("diff.patch leaves out the agent's edit to a tracked file:\n%q", whole)
	}
}

// A squash merge is told apart only when FETCH_HEAD names at most mostTips (32) commits. A plain `git fetch` of a remote with more
// branches than that writes a line for each, so squashing origin/main records the upstream files as the turn's own.
func TestSquashMergeFromARemoteWithManyBranchesIsToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := range 40 {
		gitIn(t, upstream, "", "branch", "topic-"+strconv.Itoa(i))
	}
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "merge", "--quiet", "--squash", "origin/main")
	gitIn(t, work, "", "commit", "--quiet", "-m", "squashed upstream")
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s: the reader is shown diff.patch, with the squashed upstream files as the turn's own", runner.OwnPatch)
	}
	if strings.Contains(own, "pulled.txt") || !strings.Contains(own, "own.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// Somebody else pushes upstream while the turn runs, and the agent pulls it: the pull's files are counted as the turn's, because a
// fetched commit counts as brought only when it was made before the turn began.
func TestAPullOfACommitPushedDuringTheTurnIsThePulls(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	when := time.Now().Add(time.Second).UTC().Format(time.RFC3339)
	write(t, filepath.Join(upstream, "pulled.txt"), "from upstream\n")
	gitIn(t, upstream, when, "add", "-A")
	gitIn(t, upstream, when, "commit", "--quiet", "-m", "theirs, pushed while the turn ran")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s: the reader is shown diff.patch, with the pulled file as the turn's own", runner.OwnPatch)
	}
	if strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch holds the pulled file:\n%s", own)
	}
}

// A pull brings d/new.txt, and the agent then makes d a link. check-ignore refuses the whole batch ("beyond a symbolic link"), so the
// turn's own patch is lost and the reader sees the pull's files as the turn's.
func TestAFolderMadeALinkAfterAPullKeepsTheTurnsPatch(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.MkdirAll(filepath.Join(upstream, "d"), 0o755))
	write(t, filepath.Join(upstream, "d", "new.txt"), "from upstream\n")
	write(t, filepath.Join(upstream, "pulled.txt"), "from upstream\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	must(t, os.RemoveAll(filepath.Join(work, "d")))
	must(t, os.Mkdir(filepath.Join(work, "elsewhere"), 0o755))
	write(t, filepath.Join(work, "elsewhere", "x.txt"), "x\n")
	must(t, os.Symlink("elsewhere", filepath.Join(work, "d")))
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s: the reader is shown diff.patch, with pulled.txt as the turn's own", runner.OwnPatch)
	}
	if strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch holds the pulled file:\n%s", own)
	}
}

// The agent's own commit, pushed and fetched back, is the turn's own: a fetch names it, but the agent's HEAD log says it made it.
func TestTheAgentsPushedCommitStaysItsOwn(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	gitIn(t, work, "", "add", "own.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:agent-work")
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s", runner.OwnPatch)
	}
	if !strings.Contains(own, "own.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// A file the agent tracks that its ignore rules match is in the turn's patch when the agent changes it, beside a pull.
func TestAnEditToATrackedIgnoredFileIsTheTurnsBesideAPull(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	write(t, filepath.Join(upstream, ".gitignore"), "settings.local\n")
	write(t, filepath.Join(upstream, "settings.local"), "debug = false\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-f", ".gitignore", "settings.local")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "settings")
	work := dir.WorkingFolder()
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "settings.local"), "debug = true\n")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s", runner.OwnPatch)
	}
	if !strings.Contains(own, "+debug = true") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}
