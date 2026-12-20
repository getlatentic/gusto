//go:build !windows

package runner

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A file named only, as the runner writes one too large to read, reads as git writes a binary file's section without --binary:
// for files added, deleted, changed, given another mode, and named with bytes git quotes. A link is never too large, so none is here.
func TestAFileNamedOnlyIsWrittenAsGitWritesIt(t *testing.T) {
	work := t.TempDir()
	run := func(stdin string, args ...string) string {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = work
		command.Stdin = strings.NewReader(stdin)
		command.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		output, err := command.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return string(output)
	}
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run("", "init", "--quiet")
	for _, name := range []string{"changed.bin", "gone.bin", "moded.bin", "tab\there \"q\" é.bin"} {
		put(name, "\x00before "+name)
	}
	run("", "add", "-A")
	from := strings.TrimSpace(run("", "write-tree"))
	put("changed.bin", "\x00after")
	must(os.Remove(filepath.Join(work, "gone.bin")))
	must(os.Chmod(filepath.Join(work, "moded.bin"), 0o755))
	put("tab\there \"q\" é.bin", "\x00after quoted")
	put("new.bin", "\x00new")
	run("", "add", "-A")
	to := strings.TrimSpace(run("", "write-tree"))

	records := newRawRecords(100)
	records.Write([]byte(run("", "diff-tree", "-r", "-z", "--no-renames", from, to)))
	var ours bytes.Buffer
	for _, entry := range records.entries {
		writeNamedOnly(&ours, entry)
	}
	theirs := run("", "diff", "--full-index", from, to)
	if ours.String() != theirs {
		t.Errorf("the runner writes\n%s\ngit writes\n%s", ours.String(), theirs)
	}
}
