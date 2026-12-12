package web

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"hash"
	"io"
	"os"
	"slices"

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

// patchSummary is what a turn's patch says at a glance: each path it left different, once, those it deleted, and how many lines it
// added and removed. Sources is each path a rename took a file from. sums is a hash of each path's part of the patch, its exact
// bytes, so two patches can be seen to say the same of it. A summary is shared once made, and not changed.
type patchSummary struct {
	Names, Deleted, Sources []string
	Added, Removed          int
	sums                    map[string][sha256.Size]byte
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
	hashes := map[string]hash.Hash{}
	var sum hash.Hash
	eachLine(bufio.NewReaderSize(file, 64<<10), func(start []byte) io.Writer {
		files := len(reader.files)
		reader.read(string(start))
		if len(reader.files) > files {
			sum = sectionHash(hashes, reader.files[len(reader.files)-1].Name)
		}
		if sum == nil {
			return nil
		}
		return sum
	})
	return summaryOf(reader.files, hashes)
}

// sectionHash is the hash a path's part of the patch is written into; a path git lists twice, as a link that became a file, has both
// parts in one.
func sectionHash(hashes map[string]hash.Hash, name string) hash.Hash {
	if hashes[name] == nil {
		hashes[name] = sha256.New()
	}
	return hashes[name]
}

// summaryOf sums up a patch's sections. A path is named once, and is deleted only when its last section deletes it.
func summaryOf(files []diffFile, hashes map[string]hash.Hash) patchSummary {
	summary := patchSummary{sums: map[string][sha256.Size]byte{}}
	deleted := map[string]bool{}
	for _, each := range files {
		if _, seen := deleted[each.Name]; !seen {
			summary.Names = append(summary.Names, each.Name)
		}
		deleted[each.Name] = each.Deleted
		if each.From != "" {
			summary.Sources = append(summary.Sources, each.From)
		}
		summary.Added += each.Added
		summary.Removed += each.Removed
	}
	for _, name := range summary.Names {
		if deleted[name] {
			summary.Deleted = append(summary.Deleted, name)
		}
		var sum [sha256.Size]byte
		if hashes[name] != nil {
			copy(sum[:], hashes[name].Sum(nil))
		}
		summary.sums[name] = sum
	}
	return summary
}

// eachLine gives see the start of each line, without its line ending, which is all that says what the line is, and writes the
// line's exact bytes to what see gives back, a long line in parts, so no line is held whole.
func eachLine(lines *bufio.Reader, see func(start []byte) io.Writer) {
	for {
		part, err := lines.ReadSlice('\n')
		if len(part) == 0 && err != nil {
			return
		}
		out := see(bytes.TrimRight(part, "\r\n"))
		for {
			if out != nil {
				out.Write(part)
			}
			if err != bufio.ErrBufferFull {
				break
			}
			part, err = lines.ReadSlice('\n')
		}
		if err != nil {
			return
		}
	}
}

// sameAs says whether the other patch says the same of the path as this one.
func (p patchSummary) sameAs(other patchSummary, name string) bool {
	mine, in := p.sums[name]
	theirs, alsoIn := other.sums[name]
	return in && alsoIn && mine == theirs
}

// againstWhole compares a turn's own changes with its whole difference: left is each path the whole difference changes that the
// own changes do not mention, a rename's source included, and mixed each path both have but say different things of, or that only
// the own changes have. A path in mixed was changed by what was brought as well, as the agent's repository tells it, so the reader
// is told to look at it whole.
func againstWhole(own, whole patchSummary) (left, mixed []string) {
	left, mixed = []string{}, []string{}
	mentioned := map[string]bool{}
	for _, name := range append(slices.Clip(own.Names), own.Sources...) {
		mentioned[name] = true
	}
	for _, name := range whole.Names {
		switch {
		case !mentioned[name]:
			left = append(left, name)
		case !own.sameAs(whole, name):
			mixed = append(mixed, name)
		}
	}
	for _, name := range whole.Sources {
		if !mentioned[name] && !slices.Contains(left, name) {
			left = append(left, name)
		}
	}
	for _, name := range own.Names {
		if _, in := whole.sums[name]; !in {
			mixed = append(mixed, name)
		}
	}
	return left, mixed
}
