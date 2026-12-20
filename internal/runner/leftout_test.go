package runner

import (
	"slices"
	"strconv"
	"testing"
)

func TestManyLeftOutPathsAreGivenByTheirFolder(t *testing.T) {
	var paths []string
	for i := range 1000 {
		paths = append(paths, "deep/er/x"+strconv.Itoa(i))
	}
	paths = append(paths, "top.txt", "deep/one")
	kept, ok := collapsed(paths, 10)
	if !ok || !slices.Equal(kept, []string{"deep/er", "top.txt", "deep/one"}) {
		t.Errorf("collapsed to %v, %v", kept, ok)
	}
	if kept, ok := collapsed(paths[:5], 10); !ok || len(kept) != 5 {
		t.Errorf("few paths are kept as they are: %v", kept)
	}
	var top []string
	for i := range 20 {
		top = append(top, "x"+strconv.Itoa(i))
	}
	if _, ok := collapsed(top, 10); ok {
		t.Error("paths at the top cannot be given by a folder")
	}
}
