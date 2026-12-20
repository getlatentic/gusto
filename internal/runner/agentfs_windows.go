//go:build windows

package runner

import "io/fs"

// sharedFile is a file with more than one name. Windows runs no shared host, where another repository could be linked in.
func sharedFile(fs.FileInfo) bool { return false }

// openFlags are nothing more on Windows, which has no FIFO a path can name.
const openFlags = 0

// folderFlags are nothing more on Windows, which has no FIFO a path can name.
const folderFlags = 0

// privateToRunner is always so on Windows, where each user has a temp folder of their own.
func privateToRunner(fs.FileInfo) bool { return true }
