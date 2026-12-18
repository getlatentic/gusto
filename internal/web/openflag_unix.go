//go:build !windows

package web

import "syscall"

// noBlock keeps an open of a named pipe from waiting for a writer.
const noBlock = syscall.O_NONBLOCK
