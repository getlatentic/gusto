package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// gitAsBefore244 puts first on PATH a git that ignores GIT_NO_LAZY_FETCH, as every git before 2.44 does, Debian bookworm's 2.39
// among them.
func gitAsBefore244(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in git is a shell script")
	}
	real, err := exec.LookPath("git")
	must(t, err)
	wrap := t.TempDir()
	write(t, filepath.Join(wrap, "git"), "#!/bin/sh\nunset GIT_NO_LAZY_FETCH\nexec "+real+" \"$@\"\n")
	must(t, os.Chmod(filepath.Join(wrap, "git"), 0o755))
	t.Setenv("PATH", wrap+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// gitlinkMergeTurn is a turn whose brought commit moves a nested repository's gitlink to a commit it lacks, so merging what was
// brought merges the gitlink three ways; during changes the nested repository's .git before the turn ends.
func gitlinkMergeTurn(t *testing.T, during func(subGit string)) task.Dir {
	t.Helper()
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sub := filepath.Join(work, "sub")
	must(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "", "init", "--quiet")
	write(t, filepath.Join(sub, "a"), "w\n")
	gitIn(t, sub, "2026-01-01T00:00:00Z", "add", "a")
	gitIn(t, sub, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "w")
	first := gitOutIn(t, sub, "rev-parse", "HEAD")
	write(t, filepath.Join(sub, "a"), "x\n")
	gitIn(t, sub, "2026-01-01T00:00:00Z", "commit", "--quiet", "-am", "x")
	gitIn(t, work, "", "update-index", "--add", "--cacheinfo", "160000,"+first+",sub")
	gitIn(t, work, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "gitlink")
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	gitIn(t, work, "", "update-index", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+",sub")
	tree := gitOutIn(t, work, "write-tree")
	gitIn(t, work, "", "update-index", "--cacheinfo", "160000,"+first+",sub")
	made := exec.Command("git", "-C", work, "-c", "user.name=x", "-c", "user.email=x@x", "commit-tree", tree, "-p", head, "-m", "brought")
	made.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2026-01-02T00:00:00Z")
	brought, err := made.Output()
	must(t, err)
	gitIn(t, work, "", "update-ref", "refs/remotes/origin/main", strings.TrimSpace(string(brought)))
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "update-ref", "refs/heads/main", strings.TrimSpace(string(brought)))
	during(filepath.Join(sub, ".git"))
	finished := make(chan error, 1)
	go func() { finished <- runner.Diff(dir, before) }()
	select {
	case err := <-finished:
		must(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("the turn was held by its nested repository")
	}
	return dir
}

// Merging a gitlink the agent's nested repository holds starts no fetch its configuration names, on a git too old to be told not to.
func TestMergingANestedRepositorysGitlinkStartsNoFetch(t *testing.T) {
	gitAsBefore244(t)
	marker := filepath.Join(t.TempDir(), "ran")
	gitlinkMergeTurn(t, func(subGit string) {
		for _, pair := range [][2]string{{"core.repositoryformatversion", "1"}, {"extensions.partialClone", "origin"},
			{"remote.origin.promisor", "true"}, {"remote.origin.url", "ssh://example.invalid/x"}, {"core.sshCommand", "touch " + marker + "; false"}} {
			gitIn(t, filepath.Dir(subGit), "", "config", pair[0], pair[1])
		}
	})
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the runner ran a program the nested repository's configuration named")
	}
}

// A nested repository whose configuration includes a FIFO does not hold the turn, and the rest of the folder is still recorded.
func TestANestedRepositoryIncludingAFifoDoesNotHoldTheTurn(t *testing.T) {
	dir := gitlinkMergeTurn(t, func(subGit string) {
		fifo := filepath.Join(subGit, "wait")
		if err := mkfifo(fifo); err != nil {
			t.Skip("no FIFOs here:", err)
		}
		gitIn(t, filepath.Dir(subGit), "", "config", "include.path", fifo)
		write(t, filepath.Join(filepath.Dir(filepath.Dir(subGit)), "own.txt"), "mine\n")
	})
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "own.txt") {
		t.Errorf("the turn's own file is not recorded:\n%s", whole)
	}
}
