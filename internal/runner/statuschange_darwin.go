package runner

import (
	"io/fs"
	"syscall"
)

// statusChanged is when the file's status last changed, which, unlike when its contents did, nobody can set back.
func statusChanged(info fs.FileInfo) (indexTime, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return indexTime{}, false
	}
	return indexTime{uint32(stat.Ctimespec.Sec), uint32(stat.Ctimespec.Nsec)}, true
}
