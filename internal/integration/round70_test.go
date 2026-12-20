package integration

import (
	"os"
	"strings"
	"testing"
)

// unpack documents that "the files, the folders and the bytes written are counted as they are written".
func TestReview70FoldersAreCountedAgainstTheLimit(t *testing.T) {
	var folders []member
	for i := range MaxFiles + 1 {
		folders = append(folders, member{name: "d" + itoa(i) + "/"})
	}
	for kind, data := range map[string][]byte{"zip": zipOf(t, folders...), "tar.gz": tarGzOf(t, folders...)} {
		parent := t.TempDir()
		_, err := Unpack(data, parent)
		made := 0
		if left, _ := os.ReadDir(parent); len(left) > 0 {
			made = len(left)
		}
		if err == nil {
			t.Errorf("%s: an archive of %d empty folders (limit %d files) was unpacked", kind, len(folders), MaxFiles)
		} else if !strings.Contains(err.Error(), "more than") {
			t.Errorf("%s: err = %v (made %d)", kind, err, made)
		}
	}
}
