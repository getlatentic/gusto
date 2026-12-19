package web

import (
	"fmt"
	"io/fs"
	"syscall"
)

// changeStamp is the inode and change time of a file.
func changeStamp(info fs.FileInfo) (string, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%d/%d.%d", stat.Ino, stat.Ctimespec.Sec, stat.Ctimespec.Nsec), true
}
