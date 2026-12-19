package web

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

func TestJobPageWorkDoesNotGrowWithOutFiles(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "big", leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "x"}})
	dir := task.Dir(filepath.Join(site.index.Root(), "big"))
	f, _ := os.Create(dir.OutFile("huge.bin"))
	f.Truncate(3 << 30)
	f.Close()
	sign(t, dir, *passed)
	// The first load checks the record, which reads its files; the next ones, while nothing has changed, do not.
	site.ask(t, "GET", "/app/api/jobs/big", nil)
	start := time.Now()
	got := site.ask(t, "GET", "/app/api/jobs/big", nil)
	t.Logf("code=%d took %v", got.Code, time.Since(start))
	if d := time.Since(start); d > time.Second {
		t.Errorf("the page of a run with one 3 GB file in out/ took %v: it hashes every file of out/ on each load", d)
	}
}
