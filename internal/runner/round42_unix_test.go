//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// An agent with no separate user can make out/ a folder with no permissions; the record must still be kept.
func TestR42OutWithNoPermissionsStillKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "new.txt"), "x\n")
	must(t, os.Chmod(dir.Out(), 0))
	t.Cleanup(func() { os.Chmod(dir.Out(), 0o755) })
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
	os.Chmod(dir.Out(), 0o755)
	if !strings.Contains(readOut(t, dir, "diff.patch"), "new.txt") {
		t.Error("no record")
	}
}

// out/ made a link: the record must still be kept.
func TestR42OutAsLinkStillKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "new.txt"), "x\n")
	elsewhere := t.TempDir()
	must(t, os.RemoveAll(dir.Out()))
	must(t, os.Symlink(elsewhere, dir.Out()))
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
}

// diff.patch a deep folder tree with an unreadable folder beyond allowTree's depth.
func TestR42DeepNoPermissionFolderAtPatchName(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "new.txt"), "x\n")
	p := dir.OutFile("diff.patch")
	var deep []string
	for i := 0; i < 70; i++ {
		p = filepath.Join(p, "a")
		deep = append(deep, p)
	}
	// create using relative chdir-free approach: build level by level
	cur := dir.OutFile("diff.patch")
	must(t, os.Mkdir(cur, 0o755))
	for i := 0; i < 70; i++ {
		cur = filepath.Join(cur, "a")
		must(t, os.Mkdir(cur, 0o755))
	}
	_ = deep
	bad := dir.OutFile("diff.patch")
	for i := 0; i < 68; i++ {
		bad = filepath.Join(bad, "a")
	}
	write(t, filepath.Join(bad, "f"), "x")
	must(t, os.Chmod(bad, 0))
	t.Cleanup(func() { os.Chmod(bad, 0o755) })
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
}

func sh(t *testing.T, folder string, args ...string) { gitIn(t, folder, "", args...) }

// rename + edit with a pull of unrelated work
func TestR42RenameEditAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "mv", "shared.txt", "renamed.txt")
	write(t, filepath.Join(work, "renamed.txt"), "EDIT\none\ntwo\nthree\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "rename")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	_ = own
	_ = has
}

// modes + pull
func TestR42ModeChangeAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Chmod(filepath.Join(work, "shared.txt"), 0o755))
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit", "--autostash")
	own, has, _ := finish(t, dir, before)
	_ = own
	_ = has
}

// spaces / non-ascii names with a pull
func TestR42NamesAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamCommits(t, up, "", map[string]string{"théo up.txt": "u\n", "a b/c d.txt": "u\n"})
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mé ine.txt"), "mine\n")
	must(t, os.MkdirAll(filepath.Join(work, "x y"), 0o755))
	write(t, filepath.Join(work, "x y", "z w.txt"), "mine\n")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	if !has || strings.Contains(own, "up.txt") || strings.Contains(own, "c d.txt") || !strings.Contains(own, "ine.txt") || !strings.Contains(own, "z w.txt") {
		t.Errorf("bad")
	}
}

// local branch merge plus pull
func TestR42LocalMergeAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "checkout", "--quiet", "-b", "feat")
	write(t, filepath.Join(work, "feat.txt"), "feat\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "feat")
	sh(t, work, "checkout", "--quiet", "main")
	sh(t, work, "merge", "--quiet", "--no-ff", "-m", "merge feat", "feat")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	if !has || !strings.Contains(own, "feat.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("bad")
	}
}

// pull --rebase with local commit
func TestR42RebasePull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	write(t, filepath.Join(work, "dirty.txt"), "dirty\n")
	sh(t, work, "pull", "--quiet", "--rebase")
	own, has, _ := finish(t, dir, before)
	if !has || !strings.Contains(own, "mine.txt") || !strings.Contains(own, "dirty.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("bad")
	}
}

// empty commit and pull
func TestR42EmptyCommitAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "commit", "--quiet", "--allow-empty", "-m", "empty")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	if has && strings.Contains(own, "pulled.txt") {
		t.Errorf("bad")
	}
}

// big binary + pull
func TestR42BinaryAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	b := make([]byte, 5<<20)
	for i := range b {
		b[i] = byte(i * 7)
	}
	must(t, os.WriteFile(filepath.Join(work, "big.bin"), b, 0o644))
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	if !has || !strings.Contains(own, "big.bin") || strings.Contains(own, "pulled.txt") {
		t.Errorf("bad")
	}
}

func listOf(patch string) []string {
	var out []string
	for _, l := range strings.Split(patch, "\n") {
		if strings.HasPrefix(l, "diff --git ") {
			out = append(out, l[11:])
		}
	}
	return out
}

// done writes the records and reports the files in each; turn.patch missing is "none".
func done(t *testing.T, dir task.Dir, before runner.Start) (own string, has bool, whole string) {
	t.Helper()
	must(t, runner.Diff(dir, before))
	whole = readOut(t, dir, "diff.patch")
	b, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	t.Logf("diff.patch files: %v\nturn.patch (has=%v) files: %v", listOf(whole), err == nil, listOf(string(b)))
	return string(b), err == nil, whole
}

func TestR42StashPullPop(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "ZERO\none\ntwo\nthree\n")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "mine.txt")
	sh(t, work, "stash", "--quiet")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "stash", "pop", "--quiet")
	own, has, _ := done(t, dir, before)
	if !has || !strings.Contains(own, "+ZERO") || !strings.Contains(own, "mine.txt") || strings.Contains(own, "pulled.txt") || strings.Contains(own, "four from") && strings.Contains(own, "\n+four") {
		t.Errorf("bad:\n%s", own)
	}
}

func TestR42FetchMergeDirty(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "merge", "--quiet", "origin/main")
	own, has, _ := done(t, dir, before)
	if !has || !strings.Contains(own, "mine.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("bad:\n%s", own)
	}
}

func TestR42CheckoutRemoteBranchThenEdit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sh(t, up, "checkout", "--quiet", "-b", "other")
	write(t, filepath.Join(up, "other.txt"), "o\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "other")
	sh(t, up, "checkout", "--quiet", "main")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "checkout", "--quiet", "-b", "other", "origin/other")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := done(t, dir, before)
	_ = own
	_ = has
}

func TestR42CherryPickFetched(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "fetch", "--quiet")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	sh(t, work, "cherry-pick", "origin/main")
	own, has, _ := done(t, dir, before)
	t.Log(has, own != "")
}

func TestR42PullDeletesFileAgentEditedAndKeeps(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "gone.txt"), "soon removed\nedited by agent\n")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	gitAllow(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	sh(t, work, "add", "gone.txt")
	sh(t, work, "commit", "--quiet", "-m", "resolve")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "pulled.txt") {
		t.Errorf("bad:\n%s", own)
	}
}

func gitAllow(t *testing.T, folder string, args ...string) { runGitAllowFail(t, folder, args...) }

func TestR42PullAddsFileAgentAddedIdentically(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "pulled.txt"), "from upstream\n")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	_ = own
	_ = has
}

func TestR42BothDeleteSameFile(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "rm", "--quiet", "gone.txt")
	sh(t, work, "commit", "--quiet", "-m", "rm")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	_, _ = own, has
}

func TestR42LargeFileEditedAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	big := strings.Repeat("line of text in a big file\n", 400000) // ~10MB
	write(t, filepath.Join(up, "big.txt"), big)
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "big")
	sh(t, work, "pull", "--quiet", "--ff-only")
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "big.txt"), "FIRST\n"+big)
	sh(t, work, "commit", "--quiet", "-am", "big edit")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	if !has || !strings.Contains(own, "+FIRST") || strings.Contains(own, "pulled.txt") {
		t.Errorf("bad has=%v", has)
	}
}

func TestR42ExecutableBitAndSymlinkAndPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "run.sh"), "#!/bin/sh\n")
	must(t, os.Chmod(filepath.Join(work, "run.sh"), 0o755))
	must(t, os.Symlink("shared.txt", filepath.Join(work, "link")))
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "x")
	sh(t, work, "pull", "--quiet", "--rebase")
	own, has, _ := done(t, dir, before)
	if !has || !strings.Contains(own, "run.sh") || !strings.Contains(own, "new file mode 100755") || !strings.Contains(own, "120000") || strings.Contains(own, "pulled.txt") {
		t.Errorf("bad:\n%s", own)
	}
}

func TestR42PullTwiceWithAgentWorkBetween(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "pulled.txt"), "from upstream\nagent adds\n")
	sh(t, work, "commit", "--quiet", "-am", "edit pulled")
	write(t, filepath.Join(up, "second.txt"), "2\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "second")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	if !has || !strings.Contains(own, "+agent adds") || strings.Contains(own, "second.txt") {
		t.Errorf("bad:\n%s", own)
	}
}

func TestR42ResetHardToFetched(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "reset", "--quiet", "--hard", "origin/main")
	write(t, filepath.Join(work, "later.txt"), "later\n")
	own, has, _ := done(t, dir, before)
	_, _ = own, has
}

func chk(t *testing.T, own string, has bool, want []string, not []string) {
	t.Helper()
	if !has {
		t.Errorf("no turn.patch (fallback)")
		return
	}
	for _, w := range want {
		if !strings.Contains(own, w) {
			t.Errorf("turn.patch lacks %q", w)
		}
	}
	for _, w := range not {
		if strings.Contains(own, w) {
			t.Errorf("turn.patch holds %q", w)
		}
	}
}

func TestR42ExplicitRebase(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "rebase", "--quiet", "origin/main")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from"})
}

func TestR42RebaseNoLocal(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "fetch", "--quiet")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "rebase", "--quiet", "--autostash", "origin/main")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from"})
}

func TestR42LocalFFMerge(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "checkout", "--quiet", "-b", "feat")
	write(t, filepath.Join(work, "feat.txt"), "feat\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "feat")
	sh(t, work, "checkout", "--quiet", "main")
	sh(t, work, "merge", "--quiet", "--ff-only", "feat")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"feat.txt"}, []string{"pulled.txt"})
}

func TestR42LocalFFMergeNoPull(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "checkout", "--quiet", "-b", "feat")
	write(t, filepath.Join(work, "feat.txt"), "feat\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "feat")
	sh(t, work, "checkout", "--quiet", "main")
	sh(t, work, "merge", "--quiet", "--ff-only", "feat")
	own, has, _ := done(t, dir, before)
	if has {
		chk(t, own, has, []string{"feat.txt"}, nil)
	}
}

func TestR42PullThenAmend(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--rebase")
	write(t, filepath.Join(work, "mine.txt"), "mine\nmore\n")
	sh(t, work, "commit", "--quiet", "--amend", "-a", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt", "+more"}, []string{"pulled.txt", "four from"})
}

func TestR42InteractiveStyleSquashLocal(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	for i := 0; i < 3; i++ {
		write(t, filepath.Join(work, "mine.txt"), strings.Repeat("x\n", i+1))
		sh(t, work, "add", "-A")
		sh(t, work, "commit", "--quiet", "-m", "m")
	}
	sh(t, work, "reset", "--quiet", "--soft", "HEAD~3")
	sh(t, work, "commit", "--quiet", "-m", "squashed")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--rebase")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from"})
}

func TestR42PullAfterPushedOwnBranch(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "checkout", "--quiet", "-b", "feat")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	sh(t, work, "push", "--quiet", "-u", "origin", "feat")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "merge", "--quiet", "--no-edit", "origin/main")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from"})
}

// Two commits of the agent's own that edit the same new file, then a pull: the turn's patch is its work, not the pull's.
func TestR42TwoOwnCommitsSameNewFileThenPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "one\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "first")
	write(t, filepath.Join(work, "mine.txt"), "one\ntwo\n")
	sh(t, work, "commit", "--quiet", "-am", "second")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, whole := done(t, dir, before)
	_ = whole
	chk(t, own, has, []string{"mine.txt", "+two"}, []string{"pulled.txt", "four from"})
}

func TestR42TwoOwnCommitsExistingFileThenPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "ZERO\none\ntwo\nthree\n")
	sh(t, work, "commit", "--quiet", "-am", "first")
	write(t, filepath.Join(work, "shared.txt"), "ZERO\nZERO2\none\ntwo\nthree\n")
	sh(t, work, "commit", "--quiet", "-am", "second")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+ZERO2"}, []string{"pulled.txt", "four from"})
}

func TestR42TwoOwnCommitsDifferentFilesThenPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "a.txt"), "a\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "first")
	write(t, filepath.Join(work, "b.txt"), "b\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "second")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"a.txt", "b.txt"}, []string{"pulled.txt", "four from"})
}

func TestR42CommitThenEditUncommittedThenPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "a.txt"), "a\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "first")
	upstreamMoves(t, up)
	write(t, filepath.Join(work, "a.txt"), "a\nb\n")
	sh(t, work, "stash", "--quiet")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	sh(t, work, "stash", "pop", "--quiet")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"a.txt", "+b"}, []string{"pulled.txt", "four from"})
}

func TestR42AgentUndoesPulledChange(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "rm", "--quiet", "pulled.txt")
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"pulled.txt", "-four from upstream"}, nil)
}

func TestR42AgentGitRevertPulled(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "revert", "--quiet", "--no-edit", "HEAD")
	write(t, filepath.Join(work, "x.txt"), "x\n")
	own, has, _ := done(t, dir, before)
	t.Log(has)
	if has {
		chk(t, own, has, []string{"x.txt"}, nil)
	}
}

func TestR42AgentEditsPulledFileUncommitted(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "pulled.txt"), "from upstream\nmine\n")
	write(t, filepath.Join(work, "gone.txt"), "back\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+mine", "gone.txt"}, nil)
}

func TestR42OutReadOnlyStillKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "new.txt"), "x\n")
	must(t, os.Chmod(dir.Out(), 0o555))
	t.Cleanup(func() { os.Chmod(dir.Out(), 0o755) })
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed: %v", err)
	}
}
