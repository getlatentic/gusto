//go:build windows

package task

// readFlags are none on Windows, where a file of the record cannot be a pipe that holds its reader.
const readFlags = 0
