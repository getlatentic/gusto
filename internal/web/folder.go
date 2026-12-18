package web

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// changed is every file a turn changed: from its own patch when the runner told what a pull brought apart, else its whole patch.
func (s *Server) changed(dir task.Dir) []string {
	if dir.PlainOut(runner.OwnPatch) {
		return s.patches.summary(dir, runner.OwnPatch).Names
	}
	return s.patches.summary(dir, "diff.patch").Names
}

// mostShown is how much of a file the viewer draws. A folder can hold
// anything, and a page is not the place to read a gigabyte.
const mostShown = 512 << 10

// resolveInFolder resolves a path inside a folder, and refuses it when it leaves it, by a link or otherwise, or reaches
// into git's own directory. The path is as the person asked, cleaned and rooted.
func resolveInFolder(folder, asked string) (string, bool) {
	root, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, asked))
	if err != nil || !strings.HasPrefix(resolved, root+string(filepath.Separator)) || strings.Contains(asked, "/.git/") || asked == "/.git" || strings.HasPrefix(asked, "/.git/") || strings.HasSuffix(asked, "/.git") {
		return "", false
	}
	return resolved, true
}

// readSome is the first most bytes of a regular file. A file an agent made a pipe or a device is not read, and not waited for.
func readSome(path string, most int) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|noBlock, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	text := make([]byte, most)
	read, err := file.Read(text)
	if err != nil && read == 0 {
		return nil, fs.ErrNotExist
	}
	return text[:read], nil
}
