package runner_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// A conversation works in one folder, turn after turn, and nothing commits
// between them. A turn's patch is what that turn changed, not everything the
// folder has gathered since it was made.
func TestATurnsPatchHoldsOnlyWhatThatTurnChanged(t *testing.T) {
	workingFolder := t.TempDir()
	if output, err := exec.Command("git", "-C", workingFolder, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	turn := func(file, text string) string {
		t.Helper()
		dir := task.Dir(t.TempDir())
		if err := dir.Make(); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(dir.WorkingFolder()); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := os.Symlink(workingFolder, dir.WorkingFolder()); err != nil {
			t.Fatal(err)
		}
		before, err := runner.Snapshot(dir)
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(workingFolder, file), text)
		if err := runner.Diff(dir, before); err != nil {
			t.Fatal(err)
		}
		patch, err := os.ReadFile(dir.OutFile("diff.patch"))
		if err != nil {
			t.Fatal(err)
		}
		return string(patch)
	}
	first := turn("notes.md", "the secret word is heron\n")
	second := turn("other.md", "something else\n")
	if !strings.Contains(first, "notes.md") {
		t.Fatalf("the first turn's patch lacks its own change:\n%s", first)
	}
	if strings.Contains(second, "notes.md") || !strings.Contains(second, "other.md") {
		t.Fatalf("the second turn's patch should hold other.md alone:\n%s", second)
	}
	status, _ := exec.Command("git", "-C", workingFolder, "status", "--porcelain").Output()
	if !strings.Contains(string(status), "?? notes.md") {
		t.Errorf("the workspace's own index was changed: %q", status)
	}
}

// The runner is root in the box, and a workspace's git configuration belongs to
// the agent. Staging the working folder runs nothing the working folder's own .git names.
func TestStagingAWorkingFolderRunsNothingItsOwnGitConfigurationNames(t *testing.T) {
	isolateGit(t)
	// Other packages' tests stage working folders in the shared temp directory while
	// this one runs, so what is left behind is only looked for in a directory of its own.
	t.Setenv("TMPDIR", t.TempDir())
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	workingFolder := dir.WorkingFolder()
	run := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("git", append([]string{"-C", workingFolder}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	run("init", "--quiet")
	marker := filepath.Join(t.TempDir(), "ran")
	write(t, filepath.Join(workingFolder, ".gitattributes"), "* filter=x diff=x\n")
	write(t, filepath.Join(workingFolder, "code.txt"), "one\n")
	run("config", "filter.x.clean", "sh -c 'touch "+marker+"; cat'")
	run("config", "diff.x.textconv", "sh -c 'touch "+marker+"; cat'")
	run("config", "core.fsmonitor", "sh -c 'touch "+marker+"; exit 1'")
	run("config", "core.hooksPath", "/nonexistent")

	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(workingFolder, "code.txt"), "two\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the runner ran a program the workspace's git configuration named")
	}
	patch, _ := os.ReadFile(dir.OutFile("diff.patch"))
	if !strings.Contains(string(patch), "+two") || !strings.Contains(string(patch), "-one") {
		t.Errorf("the patch does not say what changed:\n%s", patch)
	}
	trees := filepath.Join(os.TempDir(), fmt.Sprintf("gusto-runner-%d", os.Getuid()))
	if entries, _ := os.ReadDir(trees); len(entries) > 0 {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "trees-") {
				if _, err := os.Stat(filepath.Join(trees, entry.Name(), "HEAD")); err == nil {
					t.Errorf("%s was left behind", entry.Name())
				}
			}
		}
	}
}

// isolateGit takes the variables a git hook exports out of this test's environment. With GIT_DIR set, the git commands a test runs in a
// temporary folder act on the repository that is being pushed, and write their configuration into it.
func isolateGit(t *testing.T) {
	t.Helper()
	names, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(names)) {
		if value, set := os.LookupEnv(name); set {
			os.Unsetenv(name)
			t.Cleanup(func() { os.Setenv(name, value) })
		}
	}
}
