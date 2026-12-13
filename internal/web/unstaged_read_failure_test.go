package web

import (
	"os"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// A list of what the record left out that could not be opened once, as when the server is out of file descriptors, is not
// remembered as a turn that left nothing out: once it can be read, the conversation says what was not recorded.
func TestAFailedReadOfTheUnstagedListIsNotCached(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
	dir := task.Dir(t.TempDir())
	os.MkdirAll(dir.Out(), 0o755)
	if err := os.WriteFile(dir.OutFile("diff.patch"), []byte(review20Patch), 0o644); err != nil {
		t.Fatal(err)
	}
	list := dir.OutFile(runner.UnstagedList)
	if err := os.WriteFile(list, []byte(`{"Paths":["big.bin"],"Count":1,"All":false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := newPatchCache()
	os.Chmod(list, 0)
	if view := cache.turnView(dir); view.Unrecorded != 0 {
		t.Fatalf("an unreadable list was read: %+v", view)
	}
	os.Chmod(list, 0o644)
	if view := cache.turnView(dir); view.Unrecorded != 1 {
		t.Errorf("the list can be read again, but the conversation still counts %d paths not recorded", view.Unrecorded)
	}
}
