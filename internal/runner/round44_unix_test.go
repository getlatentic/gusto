//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func r44Mk(t *testing.T, p string) { must(t, os.MkdirAll(filepath.Dir(p), 0o755)) }

// pulled file edited by the agent after the pull, then restored with checkout: not the turn's.
func TestR44CheckoutRestoresPulledFile(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "pulled.txt"), "edited\n")
	sh(t, work, "checkout", "--", "pulled.txt")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "shared.txt", "gone.txt"})
}

// pulled file edited after the pull: turn has just the edit.
func TestR44EditPulledFile(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "pulled.txt"), "from upstream\nand mine\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+and mine"}, []string{"+from upstream", "shared.txt", "gone.txt"})
}

func TestR44EditSharedThenPullMerge(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "ZERO\none\ntwo\nthree\n")
	sh(t, work, "commit", "-qam", "zero")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+ZERO"}, []string{"pulled.txt", "four from upstream", "gone.txt"})
}

// upstream renames a file the agent edited.
func TestR44PullRenamesEditedFile(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "ZERO\none\ntwo\nthree\n")
	sh(t, work, "commit", "-qam", "zero")
	sh(t, up, "mv", "shared.txt", "renamed.txt")
	sh(t, up, "commit", "-qm", "rename")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	t.Logf("%s", own)
	_ = has
}

// pull then amend the agent's commit.
func TestR44AmendAfterPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "mine2.txt"), "mine2\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-q", "--amend", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt", "mine2.txt"}, []string{"pulled.txt", "four from upstream", "gone.txt"})
}

// pull then soft reset to before the pull: staging holds the pull.
func TestR44SoftResetAfterPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	sh(t, work, "reset", "--soft", "HEAD~1")
	sh(t, work, "commit", "-qm", "squash")
	own, has, _ := done(t, dir, before)
	t.Logf("has=%v\n%s", has, own)
	if has {
		chk(t, own, has, []string{"mine.txt"}, nil)
	}
}

// rebase pull
func TestR44PullRebase(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--rebase")
	write(t, filepath.Join(work, "more.txt"), "more\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt", "more.txt"}, []string{"pulled.txt", "four from upstream", "gone.txt"})
}

// two pulls, work between
func TestR44TwoPulls(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "a.txt"), "a\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "a")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "b.txt"), "b\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "b")
	write(t, filepath.Join(up, "second.txt"), "second\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "second")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"a.txt", "b.txt"}, []string{"pulled.txt", "second.txt", "gone.txt"})
}

// pulled files with odd names and a mode change and a symlink
func TestR44OddNamesPulled(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	for _, n := range []string{"sp ace.txt", "q\"uote.txt", "ünï.txt", "nl\nname.txt", "-dash.txt", "tab\tname.txt"} {
		write(t, filepath.Join(up, n), "x\n")
	}
	must(t, os.Symlink("shared.txt", filepath.Join(up, "lnk")))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "odd")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"sp ace", "uote", "ünï", "nl", "-dash", "tab", "lnk"})
}

// agent chmods a pulled file after pull
func TestR44ChmodPulled(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	must(t, os.Chmod(filepath.Join(work, "pulled.txt"), 0o755))
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"old mode 100644", "new mode 100755"}, []string{"gone.txt", "+from upstream"})
}

// branch switch and merge by agent: ff merge of an own branch
func TestR44OwnBranchMergeAfterPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "checkout", "-q", "-b", "feat")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	sh(t, work, "checkout", "-q", "main")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	sh(t, work, "merge", "-q", "--no-edit", "feat")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "gone.txt", "four from upstream"})
}

// worktree add
func TestR44WorktreeAdd(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	sh(t, work, "worktree", "add", "-q", filepath.Join(filepath.Dir(work), "wt"), "-b", "wtb")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "gone.txt"})
}

// pull that deletes a file the agent edited uncommitted -> git refuses; skip. Empty commit then pull.
func TestR44EmptyCommitThenPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "commit", "-q", "--allow-empty", "-m", "empty")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "gone.txt"})
}

func TestR44OwnFFMergeThenPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "checkout", "-q", "-b", "feat")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	sh(t, work, "checkout", "-q", "main")
	sh(t, work, "merge", "-q", "--ff-only", "feat")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "gone.txt", "four from upstream"})
}

func TestR44AutostashRebasePull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	write(t, filepath.Join(work, "dirty.txt"), "dirty\n")
	sh(t, work, "add", "dirty.txt")
	write(t, filepath.Join(work, "mine.txt"), "mine\nedit\n")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--rebase", "--autostash")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt", "dirty.txt", "+edit"}, []string{"pulled.txt", "gone.txt", "four from upstream"})
}

func TestR44RevertMergeOfPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	sh(t, work, "revert", "-m", "1", "--no-edit", "HEAD")
	own, has, whole := done(t, dir, before)
	t.Logf("own=%q\nwhole=%q", own, whole)
	_ = has
}

func TestR44BigBinaryPulled(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	big := make([]byte, 20<<20)
	for i := range big {
		big[i] = byte(i * 7 >> 3)
	}
	must(t, os.WriteFile(filepath.Join(up, "big.bin"), big, 0o644))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "big")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"big.bin"})
}

// the agent edits a file upstream also edits at a different place; pull merges cleanly; both in one file
func TestR44SameFileDifferentHunks(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r43Commit(t, up, "m.txt", r43Lines(40, nil), "m")
	sh(t, work, "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "m.txt"), r43Lines(40, map[int]string{2: "MINE2"}))
	sh(t, work, "commit", "-qam", "mine")
	r43Commit(t, up, "m.txt", r43Lines(40, map[int]string{38: "THEIRS38"}), "theirs")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+MINE2"}, []string{"THEIRS38"})
}

// agent's identical edit as upstream's (both made the same change) -> merge takes it clean
func TestR44SameEditBothSides(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\nfour from upstream\n")
	sh(t, work, "commit", "-qam", "same")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt", "+four from upstream"}, []string{"pulled.txt", "gone.txt"})
}

// A deep folder tree with a folder without permissions at the turn.patch name stops Diff from keeping any record.
func TestR44DeepNoPermissionTreeAtTurnPatchStopsDiff(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "new.txt"), "x\n")
	top := dir.OutFile(runner.OwnPatch)
	must(t, os.Mkdir(top, 0o755))
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	must(t, os.Chdir(top))
	for i := 0; i < 600; i++ {
		must(t, os.Mkdir("a", 0o755))
		must(t, os.Chdir("a"))
	}
	write(t, "f", "x")
	must(t, os.Chmod(".", 0))
	os.Chdir(wd)
	t.Cleanup(func() {
		defer os.Chdir(wd)
		where := top
		if moved, _ := filepath.Glob(filepath.Join(filepath.Dir(top), ".removed-*")); len(moved) > 0 {
			where = moved[0]
		}
		os.Chdir(where)
		for i := 0; i < 600; i++ {
			os.Chmod("a", 0o755)
			os.Chdir("a")
		}
		os.Chmod(".", 0o755)
	})
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so diff.patch is not written: %v", err)
	}
}

func TestR44CherryPickOntoNewBranchFromOrigin(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "a.txt"), "a\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "a")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "-q")
	sh(t, work, "checkout", "-q", "-b", "new", "origin/main")
	sh(t, work, "cherry-pick", "main")
	write(t, filepath.Join(work, "c.txt"), "c\n")
	own, has, _ := done(t, dir, before)
	t.Logf("has=%v", has)
	if has {
		chk(t, own, has, []string{"a.txt", "c.txt"}, []string{"pulled.txt", "gone.txt", "four from upstream"})
	}
}

func TestR44DetachedOriginThenWork(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "fetch", "-q")
	sh(t, work, "checkout", "-q", "origin/main")
	write(t, filepath.Join(work, "c.txt"), "c\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "c")
	own, has, _ := done(t, dir, before)
	t.Logf("has=%v", has)
	if has {
		chk(t, own, has, []string{"c.txt"}, []string{"pulled.txt", "gone.txt", "four from upstream"})
	}
}

func TestR44MergeOriginMainAfterFetchTwoOwnCommitsThenAmend(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "a.txt"), "a\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "a")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "-q")
	sh(t, work, "merge", "-q", "--no-edit", "origin/main")
	write(t, filepath.Join(work, "b.txt"), "b\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "b")
	sh(t, work, "reset", "-q", "--soft", "HEAD~1")
	sh(t, work, "commit", "-qm", "b again")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"a.txt", "b.txt"}, []string{"pulled.txt", "gone.txt", "four from upstream"})
}

func TestR44OwnRenameThenUpstreamEditsOldName(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "mv", "shared.txt", "other.txt")
	sh(t, work, "commit", "-qm", "mv")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	t.Logf("%s", own)
	chk(t, own, has, []string{"other.txt"}, []string{"pulled.txt", "four from upstream", "gone.txt"})
}

func TestR44UpstreamChmodAgentEdits(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "ZERO\none\ntwo\nthree\n")
	sh(t, work, "commit", "-qam", "edit")
	must(t, os.Chmod(filepath.Join(up, "shared.txt"), 0o755))
	sh(t, up, "commit", "-qam", "chmod")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	t.Logf("%s", own)
	chk(t, own, has, []string{"+ZERO"}, []string{"mode"})
}

func TestR44AgentDeletesFileUpstreamEdits(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "rm", "-q", "shared.txt")
	sh(t, work, "commit", "-qm", "rm")
	upstreamMoves(t, up)
	gitAllow(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	sh(t, work, "rm", "-q", "shared.txt")
	sh(t, work, "commit", "-qm", "resolve")
	own, has, _ := done(t, dir, before)
	t.Logf("%s", own)
	_ = has
}
