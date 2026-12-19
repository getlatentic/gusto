//go:build !windows

package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitRefusesIndexPath asks git, with no file system in the way, whether it takes name as a folder of a path in an index: the
// check `git add` makes of each path it stages.
func gitRefusesIndexPath(t *testing.T, repo, blob, name string) bool {
	t.Helper()
	update := exec.Command("git", "update-index", "--add", "--cacheinfo", "100644,"+blob+","+name+"/x")
	update.Env = append(os.Environ(), "GIT_DIR="+repo, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_INDEX_FILE="+filepath.Join(repo, "index-probe"))
	return update.Run() != nil
}

// Git refuses to stage a path through a folder named .git in any case (verify_dotfile compares the name without regard to case, on
// every system), so `git add -A` fails as a whole where such a folder holds a file and the file system tells .GIT from .git. The
// existing test of takenForDotGit passes only where the file system ignores case, which hides it.
func TestR81AnyCaseOfDotGitIsTakenForDotGitWherePathsAreCaseSensitive(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	if out, err := exec.Command("git", "init", "--quiet", "--bare", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	hash := exec.Command("git", "hash-object", "-w", "--stdin")
	hash.Env = append(os.Environ(), "GIT_DIR="+repo)
	hash.Stdin = strings.NewReader("x\n")
	blob, err := hash.Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".GIT", ".Git", ".gIT"} {
		refused := gitRefusesIndexPath(t, repo, strings.TrimSpace(string(blob)), name)
		if refused && !takenForDotGit(name, false) {
			t.Errorf("git refuses to stage a file under %q, and takenForDotGit leaves it for `git add -A` to fail on", name)
		}
	}
}
