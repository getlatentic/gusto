//go:build !windows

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
)

func snapshotTimeWithEntries(t *testing.T, deep bool, n int) time.Duration {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	blob := strings.TrimSpace(gitOutput38(t, work, "rev-parse", "HEAD:shared.txt"))
	var in strings.Builder
	prefix := "x/"
	if deep {
		prefix += strings.Repeat("a/", 2040)
	}
	for i := 0; i < n; i++ {
		in.WriteString("100644 " + blob + "\t" + prefix + "f" + itoa(i) + "\n")
	}
	cmd := exec.Command("git", "-C", work, "update-index", "--add", "--index-info")
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	gitIn(t, work, "", "update-index", "--index-version", "4")
	start := time.Now()
	_, err := runner.Snapshot(dir)
	must(t, err)
	return time.Since(start)
}

// An agent index whose entries name a missing folder 2040 folders deep costs the runner a walk up that chain for each entry.
func TestAgentIndexOfDeepMissingFoldersIsLinear(t *testing.T) {
	const n = 30000
	shallow := snapshotTimeWithEntries(t, false, n)
	deep := snapshotTimeWithEntries(t, true, n)
	t.Logf("shallow %v, deep %v for %d entries", shallow, deep, n)
	if deep > 5*shallow+2*time.Second {
		t.Errorf("Snapshot with %d index entries under a missing folder 2040 deep took %v; with the folder 1 deep it took %v", n, deep, shallow)
	}
}

func gitOutput38(t *testing.T, folder string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).Output()
	must(t, err)
	return string(out)
}

// diffTimeWithDeletedPaths is how long Diff takes when the agent's commit holds n files, prefixed by a chain of folders, that its
// folder lacks, in a repository that has a sparse-checkout file, and the turn pulls.
func diffTimeWithDeletedPaths(t *testing.T, chain, n int) time.Duration {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	blob := strings.TrimSpace(gitOutput38(t, work, "rev-parse", "HEAD:shared.txt"))
	var in strings.Builder
	prefix := "d/" + strings.Repeat("a/", chain)
	for i := 0; i < n; i++ {
		in.WriteString("100644 " + blob + "\t" + prefix + "f" + itoa(i) + "\n")
	}
	cmd := exec.Command("git", "-C", work, "update-index", "--add", "--index-info")
	cmd.Stdin = strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	gitIn(t, work, "", "config", "gc.auto", "0")
	gitIn(t, work, "", "config", "maintenance.auto", "false")
	gitIn(t, work, "", "commit", "--quiet", "-m", "deep")
	gitIn(t, work, "", "reset", "--quiet", "--mixed")
	os.MkdirAll(filepath.Join(work, ".git", "info"), 0o755)
	write(t, filepath.Join(work, ".git", "info", "sparse-checkout"), "/*\n")
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	start := time.Now()
	must(t, runner.Diff(dir, before))
	return time.Since(start)
}

func TestSparseMarkLoopIsLinearInDepthOfDeletedPaths(t *testing.T) {
	const n = 100
	shallow := diffTimeWithDeletedPaths(t, 1, n)
	deep := diffTimeWithDeletedPaths(t, 2040, n)
	t.Logf("shallow %v deep %v", shallow, deep)
	if deep > 3*shallow+time.Second {
		t.Errorf("Diff with %d deleted paths 2040 folders deep took %v; 1 deep took %v", n, deep, shallow)
	}
}

// Start.Logs.Every says every log was marked, none passed over for the caps. 300 folders in logs/refs/heads, 20 of them with a branch log,
// each, are more than the 256 entries the runner lists of one folder.
func TestLogMarksSayEveryWhenFoldersWerePassedOver(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := 0; i < 300; i++ {
		folder := filepath.Join(work, ".git", "logs", "refs", "heads", "f"+itoa(i))
		must(t, os.MkdirAll(folder, 0o755))
		if i%15 == 0 {
			write(t, filepath.Join(folder, "b"), "")
		}
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	marked := 0
	for name := range before.Logs.Lengths {
		if strings.HasPrefix(name, "logs/refs/heads/") {
			marked++
		}
	}
	if marked < 20 && before.Logs.Every {
		t.Errorf("Every is true, but only %d of the 20 branch logs were marked", marked)
	}
}

// One 56 MB line of one-letter words in the HEAD log is read as the cap allows, and is not split into a field for each word.
func TestHeadLogLineOfManyWordsDoesNotMultiplyMemory(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	logPath := filepath.Join(work, ".git", "logs", "HEAD")
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	chunk := []byte(strings.Repeat("a ", 1<<20))
	for i := 0; i < 28; i++ {
		_, err = f.Write(chunk)
		must(t, err)
	}
	f.Write([]byte("\n"))
	f.Close()
	var before0, after runtime.MemStats
	runtime.ReadMemStats(&before0)
	err = runner.Diff(dir, before)
	runtime.ReadMemStats(&after)
	must(t, err)
	grown := int64(after.TotalAlloc - before0.TotalAlloc)
	t.Logf("the diff allocated %d MB for a %d MB log", grown>>20, 56)
	if grown > 4*56<<20 {
		t.Errorf("a 56 MB log line made the runner allocate %d MB", grown>>20)
	}
}
