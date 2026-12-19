//go:build !windows

package runner

import (
	"io/fs"
	"os"
	"syscall"
)

// sharedFile is a file with more than one name: a hard link could make a file of another repository look like one of this one's.
func sharedFile(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return !ok || stat.Nlink > 1
}

// openFlags open a FIFO without waiting for a writer, so the check that it is no regular file comes before any read.
const openFlags = syscall.O_NONBLOCK

// folderFlags open only a folder, so a FIFO named where a folder should be is refused, not waited on.
const folderFlags = syscall.O_NONBLOCK | syscall.O_DIRECTORY

// privateToRunner says whether the runner's own user owns a file and nobody else may read or write it.
func privateToRunner(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid() && info.Mode().Perm()&0o077 == 0
}
