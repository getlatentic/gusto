//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

func r65Exclude(t *testing.T, work, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Join(work, ".git", "info"), 0o755))
	must(t, os.WriteFile(filepath.Join(work, ".git", "info", "exclude"), []byte(text), 0o644))
}

// A file the agent tracks that .git/info/exclude matches is still shown by git when edited.
func TestR65TrackedFileMatchedByInfoExcludeIsShown(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "kept.log"), "one\n")
	sh(t, work, "add", "-f", "kept.log")
	sh(t, work, "commit", "-q", "-m", "track")
	r65Exclude(t, work, "*.log\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "kept.log"), "one\ntwo\n")
	_, _, whole := done(t, dir, before)
	if !strings.Contains(whole, "+two") {
		t.Errorf("tracked+excluded edit missing:\n%s", whole)
	}
}

// Tracked in the turn: agent adds -f a file info/exclude matches, in the turn.
func TestR65ForceAddedExcludedFileIsShown(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r65Exclude(t, work, "*.log\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "f.log"), "a\n")
	sh(t, work, "add", "-f", "f.log")
	_, _, whole := done(t, dir, before)
	if !strings.Contains(whole, "f.log") {
		t.Errorf("force-added missing:\n%s", whole)
	}
}

// Excluded at start, unexcluded at end: git status shows it untracked.
func TestR65ExcludeRemovedMidTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r65Exclude(t, work, "secret.txt\n")
	write(t, filepath.Join(work, "secret.txt"), "s\n")
	write(t, filepath.Join(work, "other.txt"), "o\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	r65Exclude(t, work, "")
	own, has, whole := done(t, dir, before)
	t.Logf("own=%q has=%v\nwhole=%s", own, has, whole)
	if has && strings.Contains(own, "other.txt") {
		t.Errorf("other.txt was there at start")
	}
}

// Not excluded at start, excluded at end: file existing at start disappears from the record -> shown as deleted?
func TestR65ExcludeAddedMidTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "later.txt"), "s\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	r65Exclude(t, work, "later.txt\n")
	_, has, whole := done(t, dir, before)
	if strings.Contains(whole, "later.txt") {
		t.Errorf("later.txt shown as change though unchanged and now ignored:\n%s (has=%v)", whole, has)
	}
}

func TestR65ExcludeSymlinkAndFifo(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.MkdirAll(filepath.Join(work, ".git", "info"), 0o755))
	p := filepath.Join(work, ".git", "info", "exclude")
	os.Remove(p)
	must(t, os.Symlink("/dev/zero", p))
	before, err := runner.Snapshot(dir)
	must(t, err)
	os.Remove(p)
	must(t, os.Symlink("/etc/hosts", p))
	write(t, filepath.Join(work, "a.txt"), "x\n")
	_, _, whole := done(t, dir, before)
	if !strings.Contains(whole, "a.txt") {
		t.Errorf("missing")
	}
	_ = time.Second
}

// A pull during the turn plus an edit to a tracked file that info/exclude matches: turn.patch should hold only the edit.
func TestR65PullPlusTrackedExcludedEdit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "kept.log"), "one\n")
	sh(t, work, "add", "-f", "kept.log")
	sh(t, work, "commit", "-q", "-m", "track")
	r65Exclude(t, work, "*.log\nignored/\n")
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "kept.log"), "one\ntwo\n")
	must(t, os.MkdirAll(filepath.Join(work, "ignored"), 0o755))
	write(t, filepath.Join(work, "ignored", "q.txt"), "q\n")
	own, has, whole := done(t, dir, before)
	if !has || !strings.Contains(own, "+two") || strings.Contains(own, "pulled.txt") || strings.Contains(own, "q.txt") || strings.Contains(whole, "q.txt") {
		t.Errorf("own(has=%v)=%s\nwhole=%s", has, own, whole)
	}
}

// The agent changes info/exclude between turns so that a pulled file is excluded at the start and not at the end.
func TestR65PullFileExcludedAtStartOnly(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r65Exclude(t, work, "pulled.txt\n")
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	r65Exclude(t, work, "")
	write(t, filepath.Join(work, "mine.txt"), "m\n")
	own, has, whole := done(t, dir, before)
	if has && strings.Contains(own, "pulled.txt") {
		t.Errorf("pull's file recorded as the turn's:\n%s", own)
	}
	_ = whole
}

func r65Hidden(t *testing.T, how string) (whole string, listed string) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	if how == "exclude" {
		r65Exclude(t, work, "hid/\n")
	} else {
		write(t, filepath.Join(work, ".gitignore"), "hid/\n")
		sh(t, work, "add", ".gitignore")
		sh(t, work, "commit", "-q", "-m", "ig")
	}
	must(t, os.MkdirAll(filepath.Join(work, "hid", "deep"), 0o755))
	write(t, filepath.Join(work, "hid", "deep", "secret"), "s\n")
	must(t, os.Chmod(filepath.Join(work, "hid", "deep", "secret"), 0))
	must(t, syscall.Mkfifo(filepath.Join(work, "hid", "pipe"), 0o644))
	must(t, os.Symlink("/etc/passwd", filepath.Join(work, "hid", "link")))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "real.txt"), "r\n")
	_, _, whole = done(t, dir, before)
	b, _ := os.ReadFile(dir.OutFile(runner.UnstagedList))
	return whole, string(b)
}

func TestR65ExcludedFolderWithOddFilesLikeGitignore(t *testing.T) {
	w1, l1 := r65Hidden(t, "exclude")
	w2, l2 := r65Hidden(t, "gitignore")
	t.Logf("exclude: %q | %q\ngitignore: %q | %q", w1, l1, w2, l2)
	if l1 != l2 && strings.Contains(l1, "hid") {
		t.Errorf("unstaged list differs: %q vs %q", l1, l2)
	}
}

// A reader that sees turn.patch next to diff.patch while Diff is still running reads a half-written file: the record is complete
// only when Diff returns, yet each file is visible, in place, as it is being written.
func TestR65ReaderNeverSeesHalfWrittenTurnPatch(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	big := strings.Repeat("0123456789abcdef\n", 4000)
	for i := range 150 {
		write(t, filepath.Join(work, fmt.Sprintf("f%03d.txt", i)), big+fmt.Sprint(i)+"\n")
	}
	stop, seen := make(chan struct{}), make(chan string, 1)
	go func() {
		defer close(seen)
		for {
			select {
			case <-stop:
				return
			default:
			}
			own, e1 := dir.ReadOut(runner.OwnPatch, 1<<30)
			whole, e2 := dir.ReadOut("diff.patch", 1<<30)
			if e1 == nil && (e2 != nil || len(own) == 0 || !strings.HasSuffix(string(own), "\n") || !strings.Contains(string(own), "f149.txt")) {
				select {
				case seen <- fmt.Sprintf("turn.patch visible with %d bytes (not complete) while diff.patch has %d bytes (err %v)", len(own), len(whole), e2):
				default:
				}
				return
			}
		}
	}()
	must(t, runner.Diff(dir, before))
	close(stop)
	if msg, ok := <-seen; ok && msg != "" {
		t.Error(msg)
	}
}

func r65PullIntoIgnored(t *testing.T, how string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	switch how {
	case "exclude":
		r65Exclude(t, work, "cache/\n*.log\n")
	default:
		write(t, filepath.Join(work, ".gitignore"), "cache/\n*.log\n")
		sh(t, work, "add", ".gitignore")
		sh(t, work, "commit", "-q", "-m", "ig")
	}
	must(t, os.MkdirAll(filepath.Join(up, "cache"), 0o755))
	write(t, filepath.Join(up, "cache", "c.txt"), "c\n")
	write(t, filepath.Join(up, "t.log"), "l\n")
	sh(t, up, "add", "-f", "-A")
	gitIn(t, up, "2026-01-02T00:00:00Z", "commit", "-q", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "mine.txt"), "m\n")
	own, has, whole := done(t, dir, before)
	if !has || !strings.Contains(own, "mine.txt") || strings.Contains(own, "c.txt") || strings.Contains(own, "t.log") {
		t.Errorf("%s: own(has=%v)=%s\nwhole=%s", how, has, own, whole)
	}
}

func TestR65PullIntoInfoExcludedPaths(t *testing.T) {
	r65PullIntoIgnored(t, "gitignore")
	r65PullIntoIgnored(t, "exclude")
}
