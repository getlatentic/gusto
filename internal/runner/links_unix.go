//go:build !windows

package runner

import (
	"io/fs"
	"syscall"
)

// sharedFile is a file with more than one name: a hard link could make a file of another repository look like one of this one's.
func sharedFile(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return !ok || stat.Nlink > 1
}
