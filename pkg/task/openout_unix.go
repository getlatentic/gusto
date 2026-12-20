//go:build !windows

package task

import "syscall"

// readFlags open a file of the record without waiting: a pipe an agent left there answers at once instead of holding the reader.
const readFlags = syscall.O_NONBLOCK
