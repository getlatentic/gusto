//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// An agent's HEAD log may hold hundreds of "merge <name>: Merge made" entries whose names are not remote-tracking branches, with a
// packed-refs of a few MB beside it: Diff reads packed-refs once, and finishes within its deadline.
func TestManyMergeEntriesWithBigPackedRefsDoNotStallDiff(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	var packed strings.Builder
	packed.WriteString("# pack-refs with: peeled fully-peeled sorted\n")
	for i := 0; i < 200_000; i++ {
		fmt.Fprintf(&packed, "%040x refs/tags/t%d\n", i+1, i)
	}
	write(t, filepath.Join(work, ".git", "packed-refs"), packed.String())
	var log strings.Builder
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&log, "%040x %040x A <a@b> 1900000000 +0000\tmerge zz: Merge made by the 'ort' strategy.\n", i+1, i+1000)
	}
	f, err := os.OpenFile(filepath.Join(work, ".git", "logs", "HEAD"), os.O_APPEND|os.O_WRONLY, 0o644)
	must(t, err)
	_, err = f.WriteString(log.String())
	must(t, err)
	must(t, f.Close())
	write(t, filepath.Join(work, "mine.txt"), "m\n")
	start := time.Now()
	must(t, runner.Diff(dir, before))
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Diff took %v for 300 forged log lines and a 14 MB packed-refs", took)
	}
}
