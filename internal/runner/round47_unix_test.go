//go:build !windows

package runner_test

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func r47lines(mark map[int]string) string {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		if m, ok := mark[i]; ok {
			fmt.Fprintf(&b, "%s\n", m)
		} else {
			fmt.Fprintf(&b, "line %d\n", i)
		}
	}
	return b.String()
}

// The start already holds the agent's earlier edit to the top of a file; two brought tips conflict on its bottom.
func TestR47EarlierEditSurvivesTipVsTip(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER EDIT"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip one"}))
	gitIn(t, up, "2026-02-01T00:00:00Z", "commit", "--quiet", "-am", "t1")
	sh(t, work, "stash", "--quiet")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "stash", "pop", "--quiet")
	sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip two"}))
	gitIn(t, up, "2026-02-02T00:00:00Z", "commit", "--quiet", "-am", "t2")
	sh(t, work, "commit", "--quiet", "-am", "mine")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit", "-X", "theirs")
	own, has, _ := done(t, dir, before)
	if has && (strings.Contains(own, "EARLIER") || strings.Contains(own, "tip ")) {
		t.Errorf("turn.patch shows the earlier edit or pulled lines:\n%s", own)
	}
}

func r47dbg(t *testing.T, work string) {
	for _, a := range [][]string{{"reflog", "--format=%h %gs"}, {"log", "--graph", "--oneline", "--all"}} {
		o, _ := exec.Command("git", append([]string{"-C", work}, a...)...).CombinedOutput()
		t.Logf("%v\n%s", a, o)
	}
}

// Upstream rewrites a commit the agent pulled; the agent pulls again. Both tips' lines are the pull's, whichever order they come in.
func TestR47PlainRewriteIsNotTheTurns(t *testing.T) {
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
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip two"}))
	gitIn(t, up, "2026-02-02T00:00:00Z", "commit", "--quiet", "-am", "t2")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit", "-X", "theirs")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "tip") {
		t.Errorf("turn.patch shows pulled lines:\n%s", own)
	}
}

func TestR47MinA(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := 0; i < 3; i++ {
		write(t, filepath.Join(up, fmt.Sprintf("s%d.txt", i)), r47lines(nil))
	}
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "shared")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{25: "UP"}))
	sh(t, up, "commit", "--quiet", "-am", "up edit")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	sh(t, work, "fetch", "--quiet")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "pre")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit", "-X", "theirs")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier edit in turn.patch:\n%s", own)
	}
}

func TestR47MinAPlain(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := 0; i < 3; i++ {
		write(t, filepath.Join(up, fmt.Sprintf("s%d.txt", i)), r47lines(nil))
	}
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "shared")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{25: "UP"}))
	sh(t, up, "commit", "--quiet", "-am", "up edit")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	sh(t, work, "fetch", "--quiet")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "pre")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier edit in turn.patch:\n%s", own)
	}
}

func TestR47MinANoCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := 0; i < 3; i++ {
		write(t, filepath.Join(up, fmt.Sprintf("s%d.txt", i)), r47lines(nil))
	}
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "shared")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{25: "UP"}))
	sh(t, up, "commit", "--quiet", "-am", "up edit")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	sh(t, work, "fetch", "--quiet")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier edit in turn.patch:\n%s", own)
	}
}

func TestR47MinAFF(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := 0; i < 3; i++ {
		write(t, filepath.Join(up, fmt.Sprintf("s%d.txt", i)), r47lines(nil))
	}
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "shared")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{25: "UP"}))
	sh(t, up, "commit", "--quiet", "-am", "up edit")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	sh(t, work, "fetch", "--quiet")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--ff-only")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier edit in turn.patch:\n%s", own)
	}
}

func TestR47MinB(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := 0; i < 3; i++ {
		write(t, filepath.Join(up, fmt.Sprintf("s%d.txt", i)), r47lines(nil))
	}
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "shared")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(up, "s1.txt"), r47lines(map[int]string{25: "UP"}))
	sh(t, up, "commit", "--quiet", "-am", "up edit")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "pre")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit", "-X", "theirs")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier edit in turn.patch:\n%s", own)
	}
}

// Work committed in an earlier turn is not this turn's, whatever the turn then does to the commit.
func TestR47AmendOfEarlierCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	sh(t, work, "commit", "--quiet", "-am", "earlier turn")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "up")
	sh(t, work, "commit", "--quiet", "--amend", "-m", "reworded")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier turn's edit in turn.patch:\n%s", own)
	}
}

func TestR47PullRebaseOverEarlierCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	sh(t, work, "commit", "--quiet", "-am", "earlier turn")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "up")
	sh(t, work, "pull", "--quiet", "--rebase")
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier turn's edit in turn.patch:\n%s", own)
	}
}

func r47dirtyThenPull(t *testing.T, pull ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "up")
	sh(t, work, pull...)
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier edit in turn.patch:\n%s", own)
	}
}

func TestR47DirtyStartPullRebaseAutostash(t *testing.T) {
	r47dirtyThenPull(t, "pull", "--quiet", "--rebase", "--autostash")
}
func TestR47DirtyStartPullAutostashMerge(t *testing.T) {
	r47dirtyThenPull(t, "pull", "--quiet", "--no-rebase", "--autostash")
}
func TestR47DirtyStartStagedPullRebase(t *testing.T) {
	r47dirtyThenPull(t, "pull", "--quiet", "--rebase", "--autostash", "--no-edit")
}

func r47committedThenUncommit(t *testing.T, then ...[]string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "EARLIER"}))
	sh(t, work, "commit", "--quiet", "-am", "earlier turn")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "up")
	sh(t, work, "reset", "--quiet", "--soft", "HEAD~1")
	for _, a := range then {
		sh(t, work, a...)
	}
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "EARLIER") {
		t.Errorf("earlier turn's edit in turn.patch:\n%s", own)
	}
}

func TestR47SoftResetThenPullRebaseAutostash(t *testing.T) {
	r47committedThenUncommit(t, []string{"pull", "--quiet", "--rebase", "--autostash"})
}
func TestR47SoftResetThenCommitAndPull(t *testing.T) {
	r47committedThenUncommit(t, []string{"commit", "--quiet", "-am", "again"}, []string{"pull", "--quiet", "--no-rebase", "--no-edit"})
}
func TestR47SoftResetThenStashPull(t *testing.T) {
	r47committedThenUncommit(t, []string{"stash", "--quiet"}, []string{"pull", "--quiet", "--ff-only"}, []string{"stash", "pop", "--quiet"})
}

func r47editAfter(t *testing.T, commitEarlier bool, pre []string, pull ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{3: "EARLIER"}))
	if commitEarlier {
		sh(t, work, "commit", "--quiet", "-am", "earlier turn")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s1.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "up")
	if pre != nil {
		sh(t, work, pre...)
	}
	sh(t, work, pull...)
	write(t, filepath.Join(work, "s0.txt"), r47lines(map[int]string{2: "NOW", 3: "EARLIER"}))
	own, has, _ := done(t, dir, before)
	if has && (strings.Contains(own, "\n+EARLIER") || strings.Contains(own, "\n-EARLIER") || !strings.Contains(own, "+NOW")) {
		t.Errorf("turn.patch wrong:\n%s", own)
	}
}

func r47rebaseOnto(t *testing.T, args ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "a0.txt"), "earlier turn\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "earlier turn")
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, args...)
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "a0.txt") {
		t.Errorf("work committed before the turn is in turn.patch:\n%s", own)
	}
}

func TestR47FetchRebaseOverEarlierCommit(t *testing.T) {
	r47rebaseOnto(t, "rebase", "--quiet", "origin/main")
}
func TestR47FetchRebaseAutostashOverEarlierCommit(t *testing.T) {
	r47rebaseOnto(t, "rebase", "--quiet", "--autostash", "origin/main")
}
func TestR47FetchMergeOverEarlierCommit(t *testing.T) {
	r47rebaseOnto(t, "merge", "--quiet", "--no-edit", "origin/main")
}
