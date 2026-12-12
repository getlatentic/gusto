package web

import (
	"bufio"
	"hash"
	"hash/fnv"
	"io"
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
// added and removed. sums is a hash of each file's part of the patch, so two patches can be seen to say the same of a file.
type patchSummary struct {
	Names, Deleted []string
	Added, Removed int
	sums           map[string]hash.Hash64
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
	summary := patchSummary{sums: map[string]hash.Hash64{}}
	var sum hash.Hash64
	eachLine(bufio.NewReaderSize(file, 64<<10), func(start []byte) io.Writer {
		files := len(reader.files)
		reader.read(string(start))
		if len(reader.files) > files {
			sum = summary.sumOf(reader.files[len(reader.files)-1].Name)
		}
		if sum == nil {
			return nil
		}
		return sum
	})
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

// eachLine gives see the start of each line, which is all that says what the line is, and writes the whole line to what see
// gives back, a long line in parts, so no line is held whole.
func eachLine(lines *bufio.Reader, see func(start []byte) io.Writer) {
	for {
		line, more, err := lines.ReadLine()
		if err != nil {
			return
		}
		out := see(line)
		for {
			if out != nil {
				out.Write(line)
			}
			if !more {
				break
			}
			if line, more, err = lines.ReadLine(); err != nil {
				return
			}
		}
		if out != nil {
			out.Write([]byte{'\n'})
		}
	}
}

// sumOf is the hash a file's part of the patch is written into; a file git lists twice has both parts in one.
func (p patchSummary) sumOf(name string) hash.Hash64 {
	if p.sums[name] == nil {
		p.sums[name] = fnv.New64a()
	}
	return p.sums[name]
}

// sameAs says whether the other patch says the same of the file as this one.
func (p patchSummary) sameAs(other patchSummary, name string) bool {
	mine, theirs := p.sums[name], other.sums[name]
	return mine != nil && theirs != nil && mine.Sum64() == theirs.Sum64()
}
