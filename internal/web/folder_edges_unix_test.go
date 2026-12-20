//go:build !windows

package web

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// A file the agent changed whose name starts with ".git" (.gitignore, .github/...) is in the folder, so its chip is not "gone".
func TestDotGitignoreChipIsNotGone(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".gitignore", ".github/workflows/ci.yml"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if chip := fileChipOf(root, name, false); chip.Gone != "" {
			t.Errorf("%s in the folder is shown as %q", name, chip.Gone)
		}
	}
}

// A named pipe an agent left in its folder is not opened for a preview or a download: the request answers, and does not wait for a writer.
func TestRawOfAPipeInTheFolderDoesNotHang(t *testing.T) {
	site, id, folder := viewerSite(t)
	pipe := filepath.Join(folder, "pipe.txt")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan int, 1)
	go func() { done <- site.ask(t, "GET", "/instances/"+id+"/raw?path=pipe.txt", nil).Code }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Error("folderRaw waits on a named pipe in the agent's folder")
		release, _ := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if release != nil {
			release.Close()
		}
	}
}

// A named pipe named like a document is not opened to read its words: the viewer's data answers, and does not wait for a writer.
func TestViewerOfADocumentPipeDoesNotHang(t *testing.T) {
	site, id, folder := viewerSite(t)
	pipe := filepath.Join(folder, "pipe.docx")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{}, 1)
	go func() {
		viewed(t, site, id, "pipe.docx")
		done <- struct{}{}
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Error("the viewer waits on a named pipe named pipe.docx in the agent's folder")
		release, _ := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if release != nil {
			release.Close()
		}
	}
}

// A running turn that has taken more than 200 steps still shows the newest of them: the live view is what it is doing now.
func TestLiveTurnShowsItsNewestStepAfterTwoHundred(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	var steps, words strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&steps, "{\"tool\":\"Bash\",\"title\":\"step %d\",\"at\":%d}\n", i, words.Len())
		words.WriteString("thinking about it. ")
	}
	if err := os.WriteFile(dir.OutFile("commands.jsonl"), []byte(steps.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir.OutFile("transcript.log"), []byte(words.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	live := timelineOf(dir)
	last := ""
	for _, item := range live.Items {
		if item.Kind == "step" {
			last = item.What + " " + item.Detail
		}
	}
	if live.Steps != 300 || !strings.Contains(last, "step 300") {
		t.Errorf("the live view counts %d steps and its newest is %q, not step 300", live.Steps, last)
	}
}
