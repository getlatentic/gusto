//go:build !windows

package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// unstaged.json is read by the web beside diff.patch while the runner writes it; a reader must find the old list, none, or the
// whole new one, as it does for the patches.
func TestReview66UnstagedListIsNeverFoundHalfWritten(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i := range 1000 {
		paths = append(paths, fmt.Sprintf("folder/with/a/long/name/file-%04d.txt", i))
	}
	var stop atomic.Bool
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for !stop.Load() {
			if err := writeUnstagedList(dir, Unstaged{Paths: paths, Count: len(paths)}); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	defer func() { stop.Store(true); <-finished }()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(dir.OutFile(UnstagedList))
		if err != nil {
			continue
		}
		var got Unstaged
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("read unstaged.json half written: %d bytes: %v", len(data), err)
		}
	}
}
