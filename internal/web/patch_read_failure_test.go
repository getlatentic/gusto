package web

import (
	"os"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

const review20Patch = "diff --git a/a.txt b/a.txt\nnew file mode 100644\n--- /dev/null\n+++ b/a.txt\n@@ -0,0 +1 @@\n+hello\n"

// A patch that could not be opened once, as when the server is out of file descriptors, is not remembered as a patch that
// changed nothing: once it can be read, its changes are shown.
func TestAFailedReadIsNotCachedAsNoChanges(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	dir := task.Dir(t.TempDir())
	os.MkdirAll(dir.Out(), 0o755)
	path := dir.OutFile(runner.OwnPatch)
	if err := os.WriteFile(path, []byte(review20Patch), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := newPatchCache()
	os.Chmod(path, 0)
	if got := cache.summary(dir, runner.OwnPatch); len(got.Names) != 0 {
		t.Fatalf("an unreadable patch was read: %v", got.Names)
	}
	view := cache.turnView(dir)
	os.Chmod(path, 0o644)
	if got := cache.summary(dir, runner.OwnPatch); len(got.Names) != 1 {
		t.Errorf("the patch can be read again, but its summary is still %v", got.Names)
	}
	if view = cache.turnView(dir); view.Files != 1 {
		t.Errorf("the patch can be read again, but the conversation still counts %d files", view.Files)
	}
}
