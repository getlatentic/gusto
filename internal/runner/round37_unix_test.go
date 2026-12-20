//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

var _ = time.Second
var _ task.Dir

func longName(prefix string, i int) string {
	name := fmt.Sprintf("%s%05d", prefix, i)
	return name + strings.Repeat("x", 255-len(name))
}

// A deep chain of 255-byte folder names in .git/logs/refs/heads ends in folders that each hold 256 folders. The runner
// queues every folder it sees, as a full path, before it lists it, so its queue holds tens of thousands of paths a few kilobytes long.
func TestBranchLogQueueHoldsEveryPathSeen(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	top := filepath.Join(work, ".git", "logs", "refs", "heads")
	must(t, os.MkdirAll(top, 0o755))
	home, err := os.Getwd()
	must(t, err)
	must(t, os.Chdir(top))
	defer os.Chdir(home)
	const chain = 20
	for i := 0; i < chain; i++ {
		must(t, os.Mkdir(longName("c", 0), 0o755))
		must(t, os.Chdir(longName("c", 0)))
	}
	for i := 0; i < 48; i++ {
		must(t, os.Mkdir(longName("m", i), 0o755))
		must(t, os.Chdir(longName("m", i)))
		for j := 0; j < 256; j++ {
			must(t, os.Mkdir(longName("g", j), 0o755))
		}
		must(t, os.Chdir(".."))
	}
	must(t, os.Chdir(home))
	var peak atomic.Uint64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		var m runtime.MemStats
		for {
			select {
			case <-stop:
				return
			default:
			}
			runtime.ReadMemStats(&m)
			if m.HeapAlloc > peak.Load() {
				peak.Store(m.HeapAlloc)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	start := time.Now()
	_, err = runner.Snapshot(dir)
	close(stop)
	<-done
	must(t, err)
	grown := int64(peak.Load()) - int64(base.HeapAlloc)
	t.Logf("Snapshot took %v; heap grew by %d MB", time.Since(start), grown>>20)
	if grown > 48<<20 {
		t.Errorf("the folder names under .git/logs/refs/heads are about %d MB, yet the runner's heap grew by %d MB", (48*256*255)>>20, grown>>20)
	}
}
