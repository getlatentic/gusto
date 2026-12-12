package web

import (
	"bufio"
	"os"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// turnPatchName is the patch a turn's changes are read from: its own, when the runner told apart what a pull brought, and
// otherwise the whole difference.
func turnPatchName(dir task.Dir) string {
	if dir.PlainOut(runner.OwnPatch) {
		return runner.OwnPatch
	}
	return "diff.patch"
}

// patchSummary is what a turn's patch says at a glance: the files it left different, those it deleted, and how many lines it
// added and removed.
type patchSummary struct {
	Names, Deleted []string
	Added, Removed int
}

// summarizePatch reads a patch of a turn's record a line at a time and keeps no line, so a turn that wrote a huge file costs the page
// nothing more than a small one. Only the start of a long line is looked at, which is all that says what it is.
func summarizePatch(dir task.Dir, name string) patchSummary {
	if !dir.PlainOut(name) {
		return patchSummary{}
	}
	file, err := os.Open(dir.OutFile(name))
	if err != nil {
		return patchSummary{}
	}
	defer file.Close()
	reader := diffReader{counting: true}
	lines := bufio.NewReaderSize(file, 64<<10)
	for {
		line, more, err := lines.ReadLine()
		if err != nil {
			break
		}
		reader.read(string(line))
		for more && err == nil {
			_, more, err = lines.ReadLine()
		}
	}
	var summary patchSummary
	for _, each := range reader.files {
		summary.Names = append(summary.Names, each.Name)
		if each.Deleted {
			summary.Deleted = append(summary.Deleted, each.Name)
		}
		summary.Added += each.Added
		summary.Removed += each.Removed
	}
	return summary
}
