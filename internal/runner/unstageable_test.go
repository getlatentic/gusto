//go:build !windows

package runner

import (
	"os"
	"os/exec"
	"path/filepath"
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

// gitRefuses asks git whether it takes the name as an entry of an index: the check `git add` makes of every path it stages, which
// does not depend on whether the file system tells .GIT from .git.
func gitRefuses(t *testing.T, name string, link bool) bool {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	env := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_DIR="+repo, "GIT_INDEX_FILE="+filepath.Join(repo, "index-probe"))
	if output, err := exec.Command("git", "init", "--quiet", "--bare", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	hash := exec.Command("git", "hash-object", "-w", "--stdin")
	hash.Env = env
	hash.Stdin = strings.NewReader("x\n")
	blob, err := hash.Output()
	if err != nil {
		t.Fatal(err)
	}
	entry, path := "100644", name+"/config"
	if link {
		entry, path = "120000", name
	}
	update := exec.Command("git", "update-index", "--add", "--cacheinfo", entry+","+strings.TrimSpace(string(blob))+","+path)
	update.Env = env
	return update.Run() != nil
}
