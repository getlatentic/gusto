//go:build !windows

package task

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An agent that can write out/ leaves out/turn.patch as a folder tree 600 deep whose bottom folder has no permissions. The runner
// owns the record and must be able to replace the file.
func TestR44DeepNoPermissionTreeAtRecordName(t *testing.T) {
	dir := Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	top := dir.OutFile("turn.patch")
	if err := os.Mkdir(top, 0o755); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if err := os.Chdir(top); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 600; i++ {
		if err := os.Mkdir("a", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chdir("a"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("f", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(".", 0); err != nil {
		t.Fatal(err)
	}
	os.Chdir(wd)
	t.Cleanup(func() {
		defer os.Chdir(wd)
		where := top
		if moved, _ := filepath.Glob(filepath.Join(filepath.Dir(top), ".removed-*")); len(moved) > 0 {
			where = moved[0]
		}
		os.Chdir(where)
		for i := 0; i < 600; i++ {
			os.Chmod("a", 0o755)
			os.Chdir("a")
		}
		os.Chmod(".", 0o755)
	})
	if err := dir.WriteOut("turn.patch", []byte("ok")); err != nil {
		t.Fatalf("the record cannot be written: %v", err)
	}
}

// The same with more than 65536 folders in one folder, the last without permissions.
func TestR44ManyFoldersOneWithoutPermission(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	dir := Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	top := dir.OutFile("turn.patch")
	if err := os.Mkdir(top, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 65600; i++ {
		if err := os.Mkdir(filepath.Join(top, fmt.Sprintf("d%06d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Every folder holds a file and has no permissions: only the first 65536 entries read are given theirs back.
	var bad []string
	for i := 65000; i < 65600; i++ {
		p := filepath.Join(top, fmt.Sprintf("d%06d", i))
		os.WriteFile(filepath.Join(p, "f"), []byte("x"), 0o644)
		os.Chmod(p, 0)
		bad = append(bad, p)
	}
	t.Cleanup(func() {
		for _, p := range bad {
			os.Chmod(p, 0o755)
		}
	})
	if err := dir.WriteOut("turn.patch", []byte("ok")); err != nil {
		t.Fatalf("the record cannot be written: %v", err)
	}
}

// An agent that can write beside out/ swaps out/ for a link to a folder of its own choosing between the runner's check and its chmod:
// the runner changes the permissions of the folder the link points at.
func TestR44OutSwappedForALinkIsNotChmodded(t *testing.T) {
	dir := Dir(t.TempDir())
	victim := t.TempDir()
	if err := os.Chmod(victim, 0o700); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-stop:
				return
			default:
			}
			os.RemoveAll(dir.Out())
			os.Mkdir(dir.Out(), 0o600) // a folder the runner will chmod
			os.Remove(dir.Out())
			os.Symlink(victim, dir.Out())
		}
	}()
	deadline := time.Now().Add(12 * time.Second)
	hit := false
	for time.Now().Before(deadline) && !hit {
		_ = dir.RemoveOut("x")
		if info, err := os.Stat(victim); err == nil && info.Mode().Perm() == 0o755 {
			hit = true
		}
	}
	close(stop)
	<-finished
	if hit {
		t.Errorf("the runner chmodded the folder a swapped link pointed at")
	}
}
