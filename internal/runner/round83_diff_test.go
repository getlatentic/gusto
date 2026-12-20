//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func utf16le(s string) []byte {
	var out []byte
	for _, r := range s {
		out = append(out, byte(r), byte(r>>8))
	}
	return out
}

// Staging keeps every file as the agent wrote it, so diff.patch applied to the start's files gives the end's bytes. A file the
// folder's .gitattributes gives a working-tree-encoding is staged re-encoded, and diff.patch then names its UTF-8 text, which does
// not apply to the UTF-16 file the folder holds.
func TestReview83WorkingTreeEncodedFileKeepsItsBytesInDiffPatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, ".gitattributes"), "*.txt working-tree-encoding=UTF-16LE\n")
	must(t, os.WriteFile(filepath.Join(work, "u16.txt"), utf16le("one\ntwo\n"), 0o644))
	// shared.txt and gone.txt came from upstream in UTF-8 and are left alone by the check below.
	must(t, os.Remove(filepath.Join(work, "shared.txt")))
	must(t, os.Remove(filepath.Join(work, "gone.txt")))
	start := t.TempDir()
	must(t, os.WriteFile(filepath.Join(start, "u16.txt"), utf16le("one\ntwo\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(start, ".gitattributes"), []byte("*.txt working-tree-encoding=UTF-16LE\n"), 0o644))
	before, err := runner.Snapshot(dir)
	must(t, err)
	end := utf16le("one\ntwo\nthree\n")
	must(t, os.WriteFile(filepath.Join(work, "u16.txt"), end, 0o644))
	must(t, runner.Diff(dir, before))
	patch := filepath.Join(t.TempDir(), "diff.patch")
	must(t, os.WriteFile(patch, []byte(readOut(t, dir, "diff.patch")), 0o644))
	apply := exec.Command("git", "apply", "--whitespace=nowarn", patch)
	apply.Dir = start
	if out, err := apply.CombinedOutput(); err != nil {
		t.Fatalf("diff.patch does not apply to the start's files: %v: %s\n%s", err, out, readOut(t, dir, "diff.patch"))
	}
	got, _ := os.ReadFile(filepath.Join(start, "u16.txt"))
	if string(got) != string(end) {
		t.Errorf("diff.patch applied to the start's file gives %q, the end's file is %q", got, end)
	}
}
