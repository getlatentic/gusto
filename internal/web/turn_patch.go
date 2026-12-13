package web

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"hash"
	"io"
	"os"
	"slices"

	"github.com/getlatentic/gusto/pkg/task"
)

// patchSummary is what a turn's patch says at a glance: each path it left different, once, those it deleted, and how many lines it
// added and removed. Sources is each path a rename took a file from. sums is a hash of each path's part of the patch, its exact
// bytes, so two patches can be seen to say the same of it. A summary is shared once made, and not changed.
type patchSummary struct {
	Names, Deleted, Sources []string
	Added, Removed          int
	sums                    map[string][sha256.Size]byte
	// unread says the patch could not be read to its end, so the summary is not kept for the next time.
	unread bool
}

// summarizePatch reads a patch of a turn's record a line at a time and keeps no line, so a turn that wrote a huge file costs the page
// nothing more than a small one. Only the start of a long line is looked at, which is all that says what it is.
func summarizePatch(dir task.Dir, name string) patchSummary {
	if !dir.PlainOut(name) {
		return patchSummary{}
	}
	file, err := os.Open(dir.OutFile(name))
	if err != nil {
		return patchSummary{unread: true}
	}
	defer file.Close()
	reader := diffReader{counting: true}
	// One section is read and hashed at a time; when the next starts, it is added to the summary, so what is held grows by little
	// more than a name a file.
	summing := newSummary()
	section := sha256.New()
	err = eachLine(bufio.NewReaderSize(file, 64<<10), func(start []byte) io.Writer {
		reader.read(string(start))
		if len(reader.files) == 2 {
			summing.add(reader.files[0], section)
			reader.files = append(reader.files[:0], reader.files[1])
		}
		if len(reader.files) == 0 {
			return nil
		}
		return section
	})
	if len(reader.files) > 0 {
		summing.add(reader.files[0], section)
	}
	summary := summing.done()
	summary.unread = err != nil
	return summary
}

// summaryBuilder sums up a patch's sections as they are read. A path is named once, by the name its section ends with, and is
// deleted only when its last section deletes it. A path git lists twice, as a link that became a file, is summed as the hash of
// both its sections' sums in order.
type summaryBuilder struct {
	summary patchSummary
	deleted map[string]bool
	sum     []byte
}

func newSummary() *summaryBuilder {
	return &summaryBuilder{summary: patchSummary{sums: map[string][sha256.Size]byte{}}, deleted: map[string]bool{},
		sum: make([]byte, 0, sha256.Size)}
}

// add adds a section read, the hash of its bytes taken from section, which is then ready for the next.
func (b *summaryBuilder) add(file diffFile, section hash.Hash) {
	sum := [sha256.Size]byte(section.Sum(b.sum[:0]))
	section.Reset()
	earlier, seen := b.summary.sums[file.Name]
	if seen {
		sum = sha256.Sum256(append(earlier[:], sum[:]...))
	} else {
		b.summary.Names = append(b.summary.Names, file.Name)
	}
	b.summary.sums[file.Name] = sum
	// Most sections delete nothing, so only the paths deleted are kept: a path's last section says whether it is.
	if file.Deleted {
		b.deleted[file.Name] = true
	} else if seen {
		delete(b.deleted, file.Name)
	}
	if file.From != "" {
		b.summary.Sources = append(b.summary.Sources, file.From)
	}
	b.summary.Added += file.Added
	b.summary.Removed += file.Removed
}

func (b *summaryBuilder) done() patchSummary {
	for _, name := range b.summary.Names {
		if b.deleted[name] {
			b.summary.Deleted = append(b.summary.Deleted, name)
		}
	}
	return b.summary
}

// eachLine gives see the start of each line, without its line ending, which is all that says what the line is, and writes the
// line's exact bytes to what see gives back, a long line in parts, so no line is held whole. It gives back what stopped the reading
// before the end, if anything did.
func eachLine(lines *bufio.Reader, see func(start []byte) io.Writer) error {
	for {
		part, err := lines.ReadSlice('\n')
		if len(part) == 0 && err != nil {
			return readEnd(err)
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
			return readEnd(err)
		}
	}
}

// readEnd is the error that stopped a read, none when it was the end of the file.
func readEnd(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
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
			mentioned[name] = true
			left = append(left, name)
		case !own.sameAs(whole, name):
			mixed = append(mixed, name)
		}
	}
	for _, name := range whole.Sources {
		if !mentioned[name] {
			mentioned[name] = true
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
