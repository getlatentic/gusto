package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// Staging nested repositories stops when the snapshot's deadline passes, however many the agent left, and reading a reftable's refs
// runs under that deadline too.
func TestStagingNestedRepositoriesStopsAtTheDeadline(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := task.Dir(t.TempDir())
	work := dir.WorkingFolder()
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	var nested []string
	for _, name := range []string{"a", "b"} {
		repo := filepath.Join(work, name)
		for _, args := range [][]string{{"init", "--quiet", "--ref-format=reftable", repo},
			{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--allow-empty", "-m", "n"}} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		nested = append(nested, name)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	err := stageNested(ctx, dir, nil, nested, 40)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("staging nested repositories after the deadline returned %v, not the deadline's error", err)
	}
	if took := time.Since(started); took > time.Second {
		t.Errorf("staging nested repositories after the deadline took %s", took)
	}
	root, err := os.OpenRoot(work)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if head := nestedHead(ctx, root, "a", nil, newRealChain(root)); head != "" {
		t.Errorf("a reftable's HEAD was read after the deadline: %s", head)
	}
}
