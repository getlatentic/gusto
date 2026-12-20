//go:build !windows

package runner_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// The agent's repository tracks many files that its own .gitignore matches. Staging them again takes time in proportion to their
// number, not to its square.
func TestManyTrackedIgnoredFilesStageInLinearTime(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	const n = 12000
	for i := 0; i < n; i++ {
		must(t, os.WriteFile(filepath.Join(work, fmt.Sprintf("f%d.dat", i)), []byte("x\n"), 0o644))
	}
	gitIn(t, work, "", "add", "-A")
	gitIn(t, work, "", "commit", "--quiet", "-m", "many")
	write(t, filepath.Join(work, ".gitignore"), "*.dat\n")
	start := time.Now()
	before, err := runner.Snapshot(dir)
	must(t, err)
	took := time.Since(start)
	t.Logf("Snapshot of %d tracked-but-ignored files took %v", n, took)
	start = time.Now()
	must(t, runner.Diff(dir, before))
	t.Logf("Diff took %v", time.Since(start))
	if took > 2*time.Second {
		t.Errorf("Snapshot took %v for %d tracked ignored files", took, n)
	}
}

// The agent's index names many deep paths, each as long as a path may be. Each entry is checked in time in proportion to its length.
func TestDeepIndexPathsCostTimeInProportionToTheirLength(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	const n = 100
	cmd := exec.Command("git", "-C", work, "hash-object", "-w", "--stdin")
	cmd.Stdin = strings.NewReader("x\n")
	out, err := cmd.Output()
	must(t, err)
	object := strings.TrimSpace(string(out))
	var info strings.Builder
	deep := strings.Repeat("a/", 1990)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&info, "100644 %s\t%sf%d\n", object, deep, i)
	}
	update := exec.Command("git", "-C", work, "update-index", "--index-info")
	update.Stdin = strings.NewReader(info.String())
	if output, err := update.CombinedOutput(); err != nil {
		t.Fatalf("update-index: %v: %s", err, output)
	}
	start := time.Now()
	_, snapErr := runner.Snapshot(dir)
	must(t, snapErr)
	took := time.Since(start)
	t.Logf("Snapshot with %d entries of 4000-byte paths took %v", n, took)
	if took > time.Second {
		t.Errorf("Snapshot took %v for %d deep index entries", took, n)
	}
}

// A Snapshot that fails removes the runner's repository of the task, which may hold every file staged so far, from the shared temp
// folder.
func TestAFailedSnapshotRemovesItsTrees(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "big.bin"), strings.Repeat("x", 1<<20))
	must(t, os.Chmod(work, 0))
	t.Cleanup(func() { os.Chmod(work, 0o755) })
	_, err := runner.Snapshot(dir)
	if err == nil {
		t.Skip("Snapshot did not fail on this folder")
	}
	abs, aerr := filepath.Abs(dir.Path())
	must(t, aerr)
	sum := sha256.Sum256([]byte(abs))
	trees := filepath.Join(os.TempDir(), fmt.Sprintf("gusto-runner-%d", os.Getuid()), "trees-"+hex.EncodeToString(sum[:8]))
	if _, statErr := os.Stat(trees); statErr == nil {
		t.Errorf("Snapshot failed (%v) and left %s behind", err, trees)
	}
}
