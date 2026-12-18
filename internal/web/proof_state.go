package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"os"
	"path/filepath"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostStamped is how many entries of the folders the check reads whole are looked at; a larger tree is not kept.
const mostStamped = 100_000

// stateOf is a digest that changes when a file the check reads changes: each file of the task folder and of out/, and every file
// under harnesses/ and setup/, is given by its name, kind, size, modification time, change time and inode. The change time is the
// system's own and moves on any write, even one that puts the size and the modification time back; where the system gives none, or
// the tree is larger than mostStamped, the answer is empty and nothing is kept.
func stateOf(dir task.Dir) string {
	digest := sha256.New()
	left := mostStamped
	flat := []string{string(dir), dir.Out()}
	whole := []string{filepath.Join(string(dir), "harnesses"), dir.SetupDir()}
	for _, folder := range flat {
		if !stampFolder(digest, folder, false, &left) {
			return ""
		}
	}
	for _, folder := range whole {
		if !stampFolder(digest, folder, true, &left) {
			return ""
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// stampFolder adds each entry of a folder to the digest, and the entries of its folders when deep. It is false where the system
// gives no change time or more than *left entries are met.
func stampFolder(digest hash.Hash, folder string, deep bool, left *int) bool {
	entries, err := os.ReadDir(folder)
	fmt.Fprintf(digest, "%s:%v;", folder, err != nil)
	for _, entry := range entries {
		if *left--; *left < 0 {
			return false
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		changed, ok := changeStamp(info)
		if !ok {
			return false
		}
		fmt.Fprintf(digest, "%s|%v|%d|%d|%s;", entry.Name(), info.Mode(), info.Size(), info.ModTime().UnixNano(), changed)
		if deep && entry.IsDir() && !stampFolder(digest, filepath.Join(folder, entry.Name()), deep, left) {
			return false
		}
	}
	return true
}
