package web

import (
	"io"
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
	if err != nil || !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
		return "", false
	}
	// Git's own directory is refused by the path as asked and as it resolves, so a link into it is no way in; a file system that does
	// not tell .git from .GIT is told so here.
	if inGitDirectory(asked) || inGitDirectory(strings.TrimPrefix(resolved, root)) {
		return "", false
	}
	return resolved, true
}

// inGitDirectory is whether a path in a folder has git's own directory, or a file by its name, among its parts.
func inGitDirectory(rooted string) bool {
	for _, part := range strings.FieldsFunc(rooted, func(r rune) bool { return r == '/' || r == filepath.Separator }) {
		if strings.EqualFold(part, ".git") {
			return true
		}
	}
	return false
}

// openInside opens a file at a path that resolveInFolder gave, and refuses it when what was opened is not what the path names now,
// as a link swapped in after the path was resolved leaves it: the path is to have no link in it still, and to name the file opened.
func openInside(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|noBlock, 0)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	named, namedErr := os.Lstat(path)
	again, againErr := filepath.EvalSymlinks(path)
	if err != nil || namedErr != nil || againErr != nil || again != path || !os.SameFile(opened, named) {
		file.Close()
		return nil, fs.ErrNotExist
	}
	return file, nil
}

// readRegular is a whole regular file of at most most bytes. A pipe or a device is not opened for a writer, and a file longer than most
// is refused.
func readRegular(path string, most int) ([]byte, error) {
	file, err := openInside(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	text, err := io.ReadAll(io.LimitReader(file, int64(most)+1))
	if err != nil || len(text) > most {
		return nil, fs.ErrInvalid
	}
	return text, nil
}

// readSome is the first most bytes of a regular file. A file an agent made a pipe or a device is not read, and not waited for.
func readSome(path string, most int) ([]byte, error) {
	file, err := openInside(path)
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
