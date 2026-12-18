//go:build !windows

package runner_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func r45bytes(t *testing.T, p string, b []byte) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, b, 0o644))
}

// a pull that changes .gitattributes (eol=crlf) is not the turn's.
func TestR45PullChangesGitattributes(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, ".gitattributes"), "*.txt text eol=crlf\n")
	write(t, filepath.Join(up, "shared.txt"), "one\ntwo\nthree\nfour\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "attrs")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"shared.txt", ".gitattributes", "four"})
}

func TestR45PullChangesGitignoreAndAgentAddsIgnoredLooking(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, ".gitignore"), "*.log\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "ign")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{".gitignore"})
}

func TestR45ShallowClonePull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	removeTrees(t, dir)
	must(t, os.RemoveAll(work))
	sh(t, filepath.Dir(work), "clone", "--quiet", "--depth", "1", "file://"+up, filepath.Base(work))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from", "gone.txt"})
}

func TestR45ShallowClonePullFF(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	removeTrees(t, dir)
	must(t, os.RemoveAll(work))
	sh(t, filepath.Dir(work), "clone", "--quiet", "--depth", "1", "file://"+up, filepath.Base(work))
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from", "gone.txt"})
}

func TestR45SwitchCThenPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "switch", "-qc", "feat")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "-q")
	sh(t, work, "merge", "-q", "--no-edit", "origin/main")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from", "gone.txt"})
}

func TestR45RebaseOnto(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "-q")
	sh(t, work, "rebase", "-q", "--onto", "origin/main", "main~1")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from", "gone.txt"})
}

func TestR45MergeSquashOrigin(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "mine")
	upstreamMoves(t, up)
	sh(t, work, "fetch", "-q")
	sh(t, work, "merge", "-q", "--squash", "origin/main")
	sh(t, work, "commit", "-qm", "squashed")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from", "gone.txt"})
}

func TestR45PullTags(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	upstreamMoves(t, up)
	sh(t, up, "tag", "v1")
	sh(t, work, "pull", "-q", "--tags", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from", "gone.txt"})
}

func TestR45RenameAcrossDirsAndEdit(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(work, "sub/deep"), 0o755))
	sh(t, work, "mv", "shared.txt", "sub/deep/moved.txt")
	write(t, filepath.Join(work, "sub/deep/moved.txt"), "one\ntwo\nthree\nEDIT\n")
	_, _, own := done(t, dir, before)
	chk(t, own, true, []string{"+EDIT", "moved.txt"}, nil)
}

func TestR45FileToDirAndBack(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Remove(filepath.Join(work, "shared.txt")))
	r45bytes(t, filepath.Join(work, "shared.txt", "inner.txt"), []byte("inner\n"))
	_, _, own := done(t, dir, before)
	chk(t, own, true, []string{"shared.txt/inner.txt", "-one"}, nil)
}

func TestR45DirToFile(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r45bytes(t, filepath.Join(up, "d", "a.txt"), []byte("a\n"))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "d")
	sh(t, work, "pull", "-q", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "rm", "-qr", "d")
	write(t, filepath.Join(work, "d"), "now a file\n")
	_, _, own := done(t, dir, before)
	chk(t, own, true, []string{"-a", "+now a file"}, nil)
}

func TestR45ExecBitFlip(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Chmod(filepath.Join(work, "shared.txt"), 0o755))
	_, _, own := done(t, dir, before)
	chk(t, own, true, []string{"new mode 100755"}, nil)
}

func TestR45CRLFEmptyNoNewlineBinary(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r45bytes(t, filepath.Join(work, "crlf.txt"), []byte("a\r\nb\r\n"))
	r45bytes(t, filepath.Join(work, "bin.dat"), []byte{0, 1, 2, 3})
	r45bytes(t, filepath.Join(work, "nonl.txt"), []byte("x"))
	r45bytes(t, filepath.Join(work, "empty.txt"), nil)
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "c")
	before, err := runner.Snapshot(dir)
	must(t, err)
	r45bytes(t, filepath.Join(work, "crlf.txt"), []byte("a\r\nb\r\nc\r\n"))
	r45bytes(t, filepath.Join(work, "bin.dat"), []byte{0, 1, 2, 4})
	r45bytes(t, filepath.Join(work, "nonl.txt"), []byte("xy"))
	r45bytes(t, filepath.Join(work, "empty.txt"), []byte("now\n"))
	_, _, own := done(t, dir, before)
	chk(t, own, true, []string{"crlf.txt", "bin.dat", "nonl.txt", "empty.txt", "No newline at end of file", "+now"}, nil)
}

func TestR45CleanAndRestoreSource(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "shared.txt"), "one\nTWO\nthree\n")
	sh(t, work, "commit", "-qam", "edit")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "junk.txt"), "j\n")
	sh(t, work, "clean", "-fdq")
	sh(t, work, "restore", "--source=HEAD~1", "shared.txt")
	_, _, own := done(t, dir, before)
	chk(t, own, true, []string{"-TWO", "+two"}, []string{"junk"})
}

func TestR45FixupAutosquash(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "a.txt"), "a\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "a")
	write(t, filepath.Join(work, "b.txt"), "b\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "b")
	write(t, filepath.Join(work, "a.txt"), "a\nmore\n")
	sh(t, work, "commit", "-qa", "--fixup", "HEAD~1")
	cmd := []string{"-c", "sequence.editor=true", "rebase", "-q", "-i", "--autosquash", "main"}
	sh(t, work, cmd...)
	_, _, own := done(t, dir, before)
	chk(t, own, true, []string{"a.txt", "b.txt", "+more"}, nil)
}

func TestR45SparseCheckoutPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r45bytes(t, filepath.Join(up, "docs", "d.txt"), []byte("d\n"))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "docs")
	sh(t, work, "pull", "-q", "--ff-only")
	sh(t, work, "sparse-checkout", "set", "docs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	r45bytes(t, filepath.Join(work, "docs", "mine.txt"), []byte("mine\n"))
	write(t, filepath.Join(up, "docs", "d.txt"), "d\nd2\n")
	write(t, filepath.Join(up, "other.txt"), "o\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "docs2")
	sh(t, work, "pull", "-q", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"d2", "other.txt", "shared.txt"})
}

func TestR45PullFFAfterStash(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "gone.txt"), "mine edit\n")
	sh(t, work, "stash", "-q")
	upstreamMoves(t, up)
	sh(t, work, "pull", "-q", "--ff-only")
	write(t, filepath.Join(work, "new.txt"), "new\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"new.txt"}, []string{"pulled.txt", "four from"})
}

// The agent fast-forwards onto upstream's commit and amends it (as an agent that thinks the commit is its own does): the head is a
// commit the agent made, of upstream's tree. The pulled file is not the turn's.
func TestR45AmendOfAPulledCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up_1.txt"), "UP-1\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "up")
	sh(t, work, "pull", "-q", "--ff-only")
	gitIn(t, work, "2030-01-01T00:00:00Z", "commit", "-q", "--amend", "--no-edit")
	write(t, filepath.Join(work, "mine.txt"), "AGENT-5\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"UP-1"})
}

// The same with a reworded message.
func TestR45RewordOfAPulledCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up_1.txt"), "UP-1\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "up")
	sh(t, work, "pull", "-q", "--ff-only")
	gitIn(t, work, "2030-01-01T00:00:00Z", "commit", "-q", "--amend", "-m", "reworded")
	write(t, filepath.Join(work, "mine.txt"), "AGENT-5\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"UP-1"})
}

func TestR45CaseRenameByAgent(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Rename(filepath.Join(work, "shared.txt"), filepath.Join(work, "Shared.txt")))
	_, _, whole := done(t, dir, before)
	chk(t, whole, true, []string{"Shared.txt"}, nil)
}

func TestR45CaseRenameByPull(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, up, "mv", "shared.txt", "tmp.txt")
	sh(t, up, "mv", "tmp.txt", "Shared.txt")
	sh(t, up, "commit", "-qam", "case")
	write(t, filepath.Join(work, "mine.txt"), "AGENT-1\n")
	sh(t, work, "pull", "-q", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"hared.txt"})
}

func TestR45CaseRenameByPullAgentEdits(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, up, "mv", "shared.txt", "tmp.txt")
	sh(t, up, "mv", "tmp.txt", "Shared.txt")
	sh(t, up, "commit", "-qam", "case")
	sh(t, work, "pull", "-q", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "Shared.txt"), "one\ntwo\nthree\nAGENT-1\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+AGENT-1"}, nil)
}

func r45pointer(content string) string {
	sum := sha256.Sum256([]byte(content))
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", hex.EncodeToString(sum[:]), len(content))
}

// A pull brings an LFS pointer and the agent's `git lfs pull` swaps the pointer for the content: the pull's file is not the turn's.
func TestR45PulledLFSPointerSmudged(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sh(t, work, "config", "filter.lfs.process", "cat")
	sh(t, work, "config", "filter.lfs.smudge", "cat")
	sh(t, work, "config", "filter.lfs.clean", "cat")
	sh(t, work, "config", "filter.lfs.required", "false")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, ".gitattributes"), "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	write(t, filepath.Join(up, "big2.bin"), r45pointer("REALCONTENT\n"))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "lfs")
	write(t, filepath.Join(work, "mine.txt"), "AGENT-1\n")
	sh(t, work, "pull", "-q", "--no-rebase", "--no-edit")
	write(t, filepath.Join(work, "big2.bin"), "REALCONTENT\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"big2.bin", "REALCONTENT"})
}

// The same pull when the agent's own edit of the real content follows.
func TestR45PulledLFSPointerSmudgedThenEdited(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sh(t, work, "config", "filter.lfs.process", "cat")
	sh(t, work, "config", "filter.lfs.smudge", "cat")
	sh(t, work, "config", "filter.lfs.clean", "cat")
	sh(t, work, "config", "filter.lfs.required", "false")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, ".gitattributes"), "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	write(t, filepath.Join(up, "big2.bin"), r45pointer("REALCONTENT\n"))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "lfs")
	sh(t, work, "pull", "-q", "--ff-only")
	write(t, filepath.Join(work, "big2.bin"), "REALCONTENT\nAGENT-EDIT\n")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"big2.bin", "AGENT-EDIT"}, nil)
}

func TestR45PullEolCRLFThenAgentEditsThatFile(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, ".gitattributes"), "*.txt text eol=crlf\n")
	write(t, filepath.Join(up, "shared.txt"), "one\ntwo\nthree\nUP-1\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "attrs")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	b, _ := os.ReadFile(filepath.Join(work, "shared.txt"))
	t.Logf("working file: %q", b)
	r45bytes(t, filepath.Join(work, "shared.txt"), append(b, []byte("AGENT-2\r\n")...))
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+AGENT-2"}, []string{"+UP-1", ".gitattributes"})
	t.Logf("%s", own)
}

func TestR45PullEolCRLFAgentEditsBefore(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "AGENT-2\none\ntwo\nthree\n")
	write(t, filepath.Join(up, ".gitattributes"), "*.txt text eol=crlf\n")
	write(t, filepath.Join(up, "gone.txt"), "soon removed\nUP-1\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "-qm", "attrs")
	sh(t, work, "commit", "-qam", "agent")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"+AGENT-2"}, []string{"UP-1", ".gitattributes"})
}

// r45squash: the agent squash-merges what a fetch brought and commits it, then the head is put on the fetched commit another way.
func r45squash(t *testing.T, then func(work string)) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "shared.txt"), "one\ntwo\nthree\nUP-1\n")
	sh(t, up, "commit", "-qam", "up")
	write(t, filepath.Join(work, "mine.txt"), "AGENT-4\n")
	sh(t, work, "fetch", "-q")
	sh(t, work, "merge", "-q", "--squash", "origin/main")
	sh(t, work, "commit", "-qm", "sq")
	then(work)
	own, has, _ := done(t, dir, before)
	chk(t, own, has, []string{"mine.txt"}, []string{"UP-1"})
}

// Control: with nothing after the squash commit the pull's line is told apart, as it is meant to be.
func TestR45SquashCommitAlone(t *testing.T) { r45squash(t, func(string) {}) }
