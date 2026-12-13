//go:build !windows

package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// takenForDotGit refuses a name exactly when git refuses to stage a file under it, as a folder and, for .gitmodules, as a link.
func TestNamesTakenForDotGitAreTheNamesGitRefuses(t *testing.T) {
	names := []string{".git.", ".git ", ".git. .", ".GIT", ".Git..", "git~1", "GIT~1", "git~1. ", "git~2", ".git:x", "git~1:x",
		".gi\u200ct", ".git\ufeff", "\u200c.GIT", "x.git", ".gitx", "git~10", "gitx~1", ".git\\x", "git", ".gitmodules.",
		"GITMOD~1", "gitmod~4", "gitmod~5", "gi7eba~2", ".gitmodules\u200d", ".gitmodule", "gitmodules", "foo\\.git", "x\\git~1",
		"a\\.GIT.\\b", "x\\.gitmodules", "a\\b", "x\\.gitx"}
	for _, name := range names {
		for _, link := range []bool{false, true} {
			if !link && strings.Contains(strings.ToLower(name), "mod") {
				continue
			}
			refused := gitRefuses(t, name, link)
			if got := takenForDotGit(name, link); got != refused {
				t.Errorf("%q (link %v): git refuses it: %v; takenForDotGit says %v", name, link, refused, got)
			}
		}
	}
}

func gitRefuses(t *testing.T, name string, link bool) bool {
	t.Helper()
	// The repository is kept outside the work tree, so a name a file system that ignores case takes for .git is free.
	work := t.TempDir()
	env := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_DIR="+filepath.Join(t.TempDir(), "repo"),
		"GIT_WORK_TREE="+work)
	init := exec.Command("git", "init", "--quiet", "--bare", filepath.Dir(env[len(env)-2][len("GIT_DIR="):])+"/repo")
	init.Env = env[:len(env)-2]
	if output, err := init.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	if link {
		if err := os.Symlink("elsewhere", filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.Mkdir(filepath.Join(work, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, name, "config"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	add := exec.Command("git", "add", "-A")
	add.Dir = work
	add.Env = env
	return add.Run() != nil
}

// What a scan lets be staged stays under mostStagedBytes whatever sizes the files claim: files just under the large mark, many
// small ones, or more large ones than are kept.
func TestStagedFilesStayUnderTheTotalCap(t *testing.T) {
	for _, size := range []int64{63 << 20, largeFile - 1, largeFile, mostStagedFile} {
		var sizes fileSizes
		staged := map[string]int64{}
		for at := range 300_000 {
			name := strconv.Itoa(at)
			if sizes.add(name, size) {
				staged[name] = size
			}
		}
		for _, name := range sizes.overTotal() {
			delete(staged, name)
		}
		var total int64
		for _, each := range staged {
			total += each
		}
		if total > mostStagedBytes {
			t.Errorf("files of %d bytes: %d staged, past the cap of %d", size, total, mostStagedBytes)
		}
		if total < mostStagedBytes-size {
			t.Errorf("files of %d bytes: only %d staged, though more fit", size, total)
		}
	}
}
