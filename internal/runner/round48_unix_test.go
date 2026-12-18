//go:build !windows

package runner_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// start holds uncommitted EARLIER; upstream squash-copies the very same line; agent commits then pulls.
func TestR48StartHeldAndPullCopyIdentical(t *testing.T) {
	for _, mode := range []string{"--no-rebase", "--rebase"} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
		sh(t, up, "add", "-A")
		sh(t, up, "commit", "--quiet", "-m", "s0")
		sh(t, work, "pull", "--quiet", "--ff-only")
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
		before, err := runner.Snapshot(dir)
		must(t, err)
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{2: "EARLIER", 25: "UP"}))
		gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "copy")
		sh(t, work, "commit", "--quiet", "-am", "mine")
		sh(t, work, "pull", "--quiet", mode, "--no-edit")
		own, has, _ := done(t, dir, before)
		if has && (strings.Contains(own, "EARLIER") || strings.Contains(own, "UP")) {
			t.Errorf("%s: turn.patch shows start's or pulled lines:\n%s", mode, own)
		}
	}
}

// two own commits: first held by start (dirty), second not; pull afterwards that squash-copies both.
func TestR48TwoOwnFirstHeld(t *testing.T) {
	for _, mode := range []string{"--no-rebase", "--rebase"} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
		sh(t, up, "add", "-A")
		sh(t, up, "commit", "--quiet", "-m", "s0")
		sh(t, work, "pull", "--quiet", "--ff-only")
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
		before, err := runner.Snapshot(dir)
		must(t, err)
		sh(t, work, "commit", "--quiet", "-am", "c1")
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER", 10: "MINE"}))
		sh(t, work, "commit", "--quiet", "-am", "c2")
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{2: "EARLIER", 10: "MINE", 25: "UP"}))
		gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "squash of both")
		sh(t, work, "pull", "--quiet", mode, "--no-edit")
		own, has, _ := done(t, dir, before)
		if has && (strings.Contains(own, "EARLIER") || strings.Contains(own, "UP") || !strings.Contains(own, "+MINE")) {
			t.Errorf("%s: turn.patch wrong:\n%s", mode, own)
		}
	}
}

// revert of a start-held change, then a pull
func TestR48RevertOfStartHeld(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "commit", "--quiet", "-am", "c1")
	sh(t, work, "revert", "--quiet", "--no-edit", "HEAD")
	write(t, filepath.Join(up, "s1.txt"), "x\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", "up")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, whole := done(t, dir, before)
	// the turn removed EARLIER
	if has && !strings.Contains(own, "-EARLIER") {
		t.Errorf("turn.patch omits the removal of EARLIER:\n%s\nwhole:\n%s", own, whole)
	}
}

// start held a different version of the same file than the own commit finally makes.
func TestR48StartHoldsOtherVersion(t *testing.T) {
	for _, mode := range []string{"--no-rebase", "--rebase"} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
		sh(t, up, "add", "-A")
		sh(t, up, "commit", "--quiet", "-m", "s0")
		sh(t, work, "pull", "--quiet", "--ff-only")
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER v1"}))
		before, err := runner.Snapshot(dir)
		must(t, err)
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER v2", 12: "MINE"}))
		sh(t, work, "commit", "--quiet", "-am", "c1")
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{2: "EARLIER v2", 12: "MINE", 25: "UP"}))
		gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "squash")
		sh(t, work, "pull", "--quiet", mode, "--no-edit")
		own, has, _ := done(t, dir, before)
		if has && (strings.Contains(own, "UP") || !strings.Contains(own, "+EARLIER v2") || !strings.Contains(own, "+MINE") || !strings.Contains(own, "-EARLIER v1")) {
			t.Errorf("%s: wrong:\n%s", mode, own)
		}
	}
}

// Three tips: upstream rewrites a commit twice; agent pulls after each.
func TestR48RewriteOfRewrite(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	for i, v := range []string{"one", "two", "three"} {
		if i > 0 {
			sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
		}
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip " + v}))
		gitIn(t, up, "2026-02-0"+string(rune('1'+i))+"T00:00:00Z", "commit", "--quiet", "-am", v)
		sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit", "-X", "theirs")
	}
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := done(t, dir, before)
	if has && (strings.Contains(own, "tip") || !strings.Contains(own, "mine.txt")) {
		t.Errorf("wrong:\n%s", own)
	}
}

// Upstream rewrites a pulled commit; the rewrite carries an EARLIER commit date than the one it replaces (clock skew).
func TestR48RewriteNormalDates(t *testing.T) {
	r48rewriteImpl(t, "2026-02-01T00:00:00Z", "2026-02-05T00:00:00Z")
}

func TestR48RewriteWithEarlierDate(t *testing.T) {
	r48rewriteImpl(t, "2026-02-05T00:00:00Z", "2026-02-01T00:00:00Z")
}

func r48rewriteImpl(t *testing.T, d1, d2 string) {
	for _, pull := range [][]string{{"--no-rebase", "--no-edit", "-X", "theirs"}, {"--rebase"}} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
		sh(t, up, "add", "-A")
		sh(t, up, "commit", "--quiet", "-m", "s0")
		sh(t, work, "pull", "--quiet", "--ff-only")
		before, err := runner.Snapshot(dir)
		must(t, err)
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip one"}))
		gitIn(t, up, d1, "commit", "--quiet", "-am", "t1")
		sh(t, work, "pull", "--quiet", "--ff-only")
		sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip two"}))
		gitIn(t, up, d2, "commit", "--quiet", "-am", "t2")
		sh(t, work, append([]string{"pull", "--quiet"}, pull...)...)
		own, has, _ := done(t, dir, before)
		if has && strings.Contains(own, "tip") {
			t.Errorf("%v: turn.patch shows pulled lines:\n%s", pull, own)
		}
	}
}

func TestR48RewriteWithEqualDate(t *testing.T) {
	r48rewriteImpl(t, "2026-02-05T00:00:00Z", "2026-02-05T00:00:00Z")
}

// The start holds the agent's uncommitted "EARLIER v1" for line 2; the agent changes it to v2 and commits; upstream squash-merged a
// copy of v2 (it was pushed); the agent pulls. The turn replaced v1 by v2: turn.patch must say "-EARLIER v1", as diff.patch does.
func TestR48StartHoldsOtherVersionMin(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER v1"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER v2"}))
	sh(t, work, "commit", "--quiet", "-am", "c1")
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{2: "EARLIER v2", 25: "UP"}))
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "squash")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, whole := finish(t, dir, before)
	if !strings.Contains(whole, "-EARLIER v1") {
		t.Fatalf("diff.patch itself lacks it:\n%s", whole)
	}
	if has && (!strings.Contains(own, "-EARLIER v1") || strings.Contains(own, "-line 2")) {
		t.Errorf("turn.patch misstates what the turn replaced:\n%s", own)
	}
}

// A pull --rebase that conflicts is aborted: the head is back on the agent's own commit, nothing was brought.
func TestR48AbortedRebasePull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "MINE"}))
	sh(t, work, "commit", "--quiet", "-am", "mine")
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{5: "THEIRS"}))
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{9: "THEIRS1"}))
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "up")
	if err := tryGit(work, "pull", "--quiet", "--rebase"); err == nil {
		t.Fatal("expected a conflict")
	}
	sh(t, work, "rebase", "--abort")
	own, has, whole := finish(t, dir, before)
	if has && (strings.Contains(own, "THEIRS") || strings.Contains(own, "s1.txt") || !strings.Contains(own, "+MINE")) {
		t.Errorf("turn.patch is wrong after an aborted pull --rebase (whole:\n%s):\n%s", whole, own)
	}
}

func tryGit(folder string, args ...string) error {
	return exec.Command("git", append([]string{"-C", folder, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...).Run()
}

func r48aborted(t *testing.T, dirty bool, noff bool) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "START"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	if !dirty {
		t.Skip()
	}
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "START", 20: "MINE"}))
	sh(t, work, "commit", "--quiet", "-am", "mine")
	if noff {
		sh(t, work, "checkout", "--quiet", "-b", "side")
		write(t, filepath.Join(work, "s1.txt"), r47lines(map[int]string{2: "SIDE"}))
		sh(t, work, "commit", "--quiet", "-am", "side")
		sh(t, work, "checkout", "--quiet", "main")
		sh(t, work, "merge", "--quiet", "--no-edit", "--no-ff", "side")
	}
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{5: "THEIRS"}))
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{9: "THEIRS1"}))
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "up")
	if err := tryGit(work, "pull", "--quiet", "--rebase"); err == nil {
		t.Fatal("expected a conflict")
	}
	sh(t, work, "rebase", "--abort")
	own, has, whole := finish(t, dir, before)
	if has && (strings.Contains(own, "THEIRS") || strings.Contains(own, "-START") || !strings.Contains(own, "+MINE")) {
		t.Errorf("turn.patch is wrong after an aborted pull --rebase (whole:\n%s):\n%s", whole, own)
	}
}

func TestR48AbortedRebasePullStartHeld(t *testing.T)      { r48aborted(t, true, false) }
func TestR48AbortedRebasePullStartHeldMerge(t *testing.T) { r48aborted(t, true, true) }

// The agent merges a local branch with a merge commit, then a pull --rebase conflicts and is aborted: nothing was brought, so the
// turn's own changes are the whole difference.
func TestR48AbortedRebaseAfterLocalMerge(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "checkout", "--quiet", "-b", "side")
	write(t, filepath.Join(work, "s1.txt"), "SIDE\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "side")
	sh(t, work, "checkout", "--quiet", "main")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "MINE"}))
	sh(t, work, "commit", "--quiet", "-am", "mine")
	sh(t, work, "merge", "--quiet", "--no-edit", "--no-ff", "side")
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{5: "THEIRS"}))
	write(t, filepath.Join(up, "s2.txt"), "THEIRS2\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "up")
	if err := tryGit(work, "pull", "--quiet", "--rebase"); err == nil {
		t.Fatal("expected a conflict")
	}
	sh(t, work, "rebase", "--abort")
	own, has, whole := finish(t, dir, before)
	if has && own != whole {
		t.Errorf("turn.patch differs from diff.patch though nothing was brought")
	}
}

type r48opt struct{ start, upS1, sideS1, noMine bool }

func r48ab(t *testing.T, o r48opt) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	m := map[int]string{}
	if o.start {
		m[5] = "START"
	}
	write(t, filepath.Join(work, "s0.txt"), r47lines(m))
	before, err := runner.Snapshot(dir)
	must(t, err)
	if !o.noMine {
		m[20] = "MINE"
		write(t, filepath.Join(work, "s0.txt"), r47lines(m))
	}
	sh(t, work, "commit", "--quiet", "-am", "mine", "--allow-empty")
	sh(t, work, "checkout", "--quiet", "-b", "side")
	if o.sideS1 {
		write(t, filepath.Join(work, "s1.txt"), r47lines(map[int]string{2: "SIDE"}))
	} else {
		write(t, filepath.Join(work, "s3.txt"), "SIDE\n")
	}
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-am", "side")
	sh(t, work, "checkout", "--quiet", "main")
	sh(t, work, "merge", "--quiet", "--no-edit", "--no-ff", "side")
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{5: "THEIRS"}))
	if o.upS1 {
		write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{9: "THEIRS1"}))
	}
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "up")
	if err := tryGit(work, "pull", "--quiet", "--rebase"); err == nil {
		t.Skip("no conflict")
	}
	sh(t, work, "rebase", "--abort")
	own, has, whole := finish(t, dir, before)
	if has && own != whole {
		t.Errorf("turn.patch differs from diff.patch though nothing was brought")
	}
}

func TestR48AbA(t *testing.T) { r48ab(t, r48opt{start: true, upS1: true, sideS1: true}) }
func TestR48AbB(t *testing.T) { r48ab(t, r48opt{start: true, upS1: false, sideS1: true}) }
func TestR48AbC(t *testing.T) { r48ab(t, r48opt{start: true, upS1: true, sideS1: false}) }
func TestR48AbD(t *testing.T) { r48ab(t, r48opt{start: false, upS1: true, sideS1: true}) }
func TestR48AbE(t *testing.T) { r48ab(t, r48opt{start: true, upS1: false, sideS1: false}) }

// dirty start committed during the turn, a local merge commit, then a pull that brings an unrelated file.
func TestR48StartCommittedThenLocalMergeThenPull(t *testing.T) {
	for _, pull := range [][]string{{"--rebase"}, {"--no-rebase", "--no-edit"}} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
		sh(t, up, "add", "-A")
		sh(t, up, "commit", "--quiet", "-m", "s0")
		sh(t, work, "pull", "--quiet", "--ff-only")
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "START"}))
		before, err := runner.Snapshot(dir)
		must(t, err)
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "START", 20: "MINE"}))
		sh(t, work, "commit", "--quiet", "-am", "mine")
		sh(t, work, "checkout", "--quiet", "-b", "side")
		write(t, filepath.Join(work, "s3.txt"), "SIDE\n")
		sh(t, work, "add", "-A")
		sh(t, work, "commit", "--quiet", "-m", "side")
		sh(t, work, "checkout", "--quiet", "main")
		sh(t, work, "merge", "--quiet", "--no-edit", "--no-ff", "side")
		write(t, filepath.Join(up, "s2.txt"), "THEIRS\n")
		sh(t, up, "add", "-A")
		gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", "up")
		sh(t, work, append([]string{"pull", "--quiet"}, pull...)...)
		own, has, _ := done(t, dir, before)
		if has && (strings.Contains(own, "START") || strings.Contains(own, "s2.txt") || !strings.Contains(own, "+MINE")) {
			t.Errorf("%v: turn.patch wrong:\n%s", pull, own)
		}
	}
}

// The start holds the agent's uncommitted START edit. The turn adds MINE to the same file and commits both in one commit; upstream
// squash-merged a copy of that commit; the agent pulls. START was the start's, so it is not in turn.patch.
func TestR48StartHeldPartOfOneCommit(t *testing.T) {
	for _, mode := range []string{"--no-rebase", "--rebase"} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
		sh(t, up, "add", "-A")
		sh(t, up, "commit", "--quiet", "-m", "s0")
		sh(t, work, "pull", "--quiet", "--ff-only")
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "START"}))
		before, err := runner.Snapshot(dir)
		must(t, err)
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{5: "START", 20: "MINE"}))
		sh(t, work, "commit", "--quiet", "-am", "mine")
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{5: "START", 20: "MINE", 28: "UP"}))
		gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "squash of mine")
		sh(t, work, "pull", "--quiet", mode, "--no-edit")
		own, has, _ := done(t, dir, before)
		if has && (strings.Contains(own, "START") || strings.Contains(own, "UP") || !strings.Contains(own, "+MINE")) {
			t.Errorf("%s: turn.patch wrong:\n%s", mode, own)
		}
	}
}

func r48rewriteKinds(t *testing.T, second func(up string), resolve func(work string), pull ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip one"}))
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "t1")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
	second(up)
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-02-05T00:00:00Z", "commit", "--quiet", "-m", "t2")
	_ = tryGit(work, append([]string{"pull", "--quiet"}, pull...)...)
	if resolve != nil {
		resolve(work)
	}
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := done(t, dir, before)
	if has && (strings.Contains(own, "tip") || strings.Contains(own, "s0.txt") || !strings.Contains(own, "mine.txt")) {
		t.Errorf("turn.patch wrong:\n%s", own)
	}
}

func TestR48RewriteDeletesFile(t *testing.T) {
	r48rewriteKinds(t, func(up string) { sh(t, up, "rm", "--quiet", "s0.txt") }, func(work string) {
		sh(t, work, "rm", "--quiet", "s0.txt")
		sh(t, work, "commit", "--quiet", "--no-edit")
	}, "--no-rebase", "--no-edit")
}

func TestR48RewriteRenames(t *testing.T) {
	r48rewriteKinds(t, func(up string) { sh(t, up, "mv", "s0.txt", "s0b.txt") }, nil, "--no-rebase", "--no-edit")
}

func TestR48RewriteDeletesFileRebase(t *testing.T) {
	r48rewriteKinds(t, func(up string) { sh(t, up, "rm", "--quiet", "s0.txt") }, nil, "--rebase")
}

// The start holds an uncommitted START edit; the agent stashes it, pulls, and discards the stash. The turn removed START.
func r48discard(t *testing.T, upLine int) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{20: "START"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "stash", "--quiet")
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{upLine: "UP"}))
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "up")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "stash", "drop", "--quiet")
	own, has, whole := done(t, dir, before)
	if !strings.Contains(whole, "-START") {
		t.Fatalf("diff.patch lacks the removal:\n%s", whole)
	}
	if has && (!strings.Contains(own, "-START") || strings.Contains(own, "UP")) {
		t.Errorf("turn.patch hides the agent's removal of START or shows UP:\n%s", own)
	}
}

func TestR48ReplayA(t *testing.T) { r48replay(t, true, true, true) }
func TestR48ReplayB(t *testing.T) { r48replay(t, false, true, true) }
func TestR48ReplayC(t *testing.T) { r48replay(t, true, false, true) }
func TestR48ReplayD(t *testing.T) { r48replay(t, true, true, false) }
func TestR48ReplayE(t *testing.T) { r48replay(t, false, false, false) }

func r48replay(t *testing.T, autostash, pick, secondFetch bool) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{15: "START"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{19: "UP1"}))
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "up1")
	args := []string{"pull", "--quiet", "--no-rebase", "--no-edit"}
	if autostash {
		args = append(args, "--autostash")
	}
	sh(t, work, args...)
	if secondFetch {
		write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{12: "UP2"}))
		gitIn(t, up, "2026-02-02T00:00:00Z", "commit", "--quiet", "-am", "up2")
		sh(t, work, "fetch", "--quiet", "--prune")
	}
	sh(t, work, "commit", "--quiet", "-am", "pre-pick")
	if pick {
		sh(t, work, "checkout", "--quiet", "-b", "pick")
		write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{15: "START", 10: "MINE"}))
		sh(t, work, "commit", "--quiet", "-am", "picked")
		sh(t, work, "checkout", "--quiet", "main")
		sh(t, work, "cherry-pick", "pick")
	}
	own, has, _ := done(t, dir, before)
	if has && (strings.Contains(own, "START") || strings.Contains(own, "UP")) {
		t.Errorf("turn.patch shows the start's or upstream's lines:\n%s", own)
	}
}
