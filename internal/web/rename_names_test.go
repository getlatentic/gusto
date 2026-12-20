package web

import "testing"

// A file git names with quote marks it does not escape, as `x` or 'x', is named as it is, not with the marks read as Go's.
func TestRenameTargetWithBackticksKeepsItsName(t *testing.T) {
	for _, name := range []string{"`notes`", "'a'"} {
		patch := "diff --git a/old.txt b/" + name + "\nsimilarity index 100%\nrename from old.txt\nrename to " + name + "\n"
		files := parseDiff(patch)
		if len(files) != 1 || files[0].Name != name {
			t.Errorf("a file renamed to %s is named %+v", name, files)
		}
	}
}
