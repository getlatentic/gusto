//go:build !linux && !darwin

package web

import "io/fs"

// changeStamp is nothing where the system gives no change time, so a record's proof is checked on each load.
func changeStamp(fs.FileInfo) (string, bool) { return "", false }
