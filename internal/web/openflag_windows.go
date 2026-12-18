//go:build windows

package web

// noBlock is no flag: Windows opens a named pipe by a path of its own kind.
const noBlock = 0
