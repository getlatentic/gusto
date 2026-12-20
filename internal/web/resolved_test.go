package web

import (
	"path/filepath"
	"testing"
)

// resolvedPath is a path with its links followed, as the paths of a folder's files are when they are read.
func resolvedPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path
	}
	return resolved
}
