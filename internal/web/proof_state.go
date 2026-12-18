package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"github.com/getlatentic/gusto/pkg/task"
)

// stateOf is a digest that changes when a file the check reads changes: each file of the task folder, of out/ and of harnesses/ is
// given by its name, kind, size, modification time, change time and inode. The change time is the system's own and moves on any
// write, even one that puts the size and the modification time back; where the system gives none, the answer is empty and nothing
// is kept.
func stateOf(dir task.Dir) string {
	digest := sha256.New()
	for _, folder := range []string{string(dir), dir.Out(), filepath.Join(string(dir), "harnesses")} {
		entries, err := os.ReadDir(folder)
		fmt.Fprintf(digest, "%s:%v;", folder, err != nil)
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			changed, ok := changeStamp(info)
			if !ok {
				return ""
			}
			fmt.Fprintf(digest, "%s|%v|%d|%d|%s;", entry.Name(), info.Mode(), info.Size(), info.ModTime().UnixNano(), changed)
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}
