//go:build !windows

package web

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A named pipe an agent left in its folder is not waited on by the download of the folder's file.
func TestDownloadOfAPipeDoesNotHang(t *testing.T) {
	here := withTokens(t)
	where, _ := started(t, here.as(t, alice))
	id := strings.TrimPrefix(where, "/instances/")
	pipe := filepath.Join(here.server.instances.AgentFolder(id), "pipe.txt")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skip(err)
	}
	secret := signInADevice(t, here, alice)
	done := make(chan int, 1)
	go func() { done <- here.getAs(secret, "/api/instances/"+id+"/file?path=pipe.txt").Code }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Error("the file download waits on a named pipe in the agent's folder")
		if release, _ := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); release != nil {
			release.Close()
		}
	}
}

// A link inside the folder to git's directory does not give what git keeps there, as the viewer's raw does not.
func TestLinkToGitDirIsNotServed(t *testing.T) {
	site, id, folder := viewerSite(t)
	os.MkdirAll(folder+"/.git", 0o755)
	os.WriteFile(folder+"/.git/config", []byte("secret remote"), 0o644)
	os.Symlink(".git", folder+"/g")
	if got := site.ask(t, "GET", "/instances/"+id+"/raw?path=g/config", nil); got.Code == 200 {
		t.Errorf("raw of g/config answered 200 %q", got.Body.String())
	}
}

// A named pipe named like a text file is not read whole to offer it for editing: the viewer's data answers.
func TestViewerOfATextPipeDoesNotHang(t *testing.T) {
	site, id, folder := viewerSite(t)
	pipe := filepath.Join(folder, "pipe.txt")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{}, 1)
	go func() {
		viewed(t, site, id, "pipe.txt")
		done <- struct{}{}
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Error("the viewer waits on a named pipe named pipe.txt in the agent's folder")
		if release, _ := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); release != nil {
			release.Close()
		}
	}
}

// On a file system that does not tell .git from .GIT, the other case of git's directory is refused too.
func TestGitDirInOtherCaseIsRefused(t *testing.T) {
	folder := t.TempDir()
	os.MkdirAll(folder+"/.git", 0o755)
	os.WriteFile(folder+"/.git/config", []byte("secret remote"), 0o644)
	if _, err := os.Stat(folder + "/.GIT/config"); err != nil {
		t.Skip("a case-sensitive file system")
	}
	if resolved, ok := resolveInFolder(folder, "/.GIT/config"); ok {
		t.Errorf("/.GIT/config resolves to %s", resolved)
	}
}
