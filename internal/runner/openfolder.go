package runner

import (
	"errors"
	"os"
)

var errNotAFolder = errors.New("not a folder")

// openFolder opens a folder inside root, by a name the agent may have chosen, as a root of its own. Opening a root waits on a FIFO
// that never answers, so the name is first opened as a folder only, which refuses anything else at once.
func openFolder(root *os.Root, name string) (*os.Root, error) {
	file, err := root.OpenFile(name, os.O_RDONLY|folderFlags, 0)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	file.Close()
	if err != nil || !info.IsDir() {
		return nil, errNotAFolder
	}
	return root.OpenRoot(name)
}
