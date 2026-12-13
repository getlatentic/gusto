//go:build !darwin && !linux

package runner

import "io/fs"

// statusChanged is not known here: a file is told unchanged by its size and when its contents changed, as git does here.
func statusChanged(fs.FileInfo) (indexTime, bool) { return indexTime{}, false }
