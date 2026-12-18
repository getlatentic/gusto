package web

import (
	"bufio"
	"bytes"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// readPatch reads a patch of the record a line at a time, drawing at most drawn bytes of it. The encoded contents of a binary
// file are passed over and not counted, so an image early in the patch cannot use up what the page reads and hide the text
// changes after it; past mostPassedOver of them the patch is cut, so a page load costs no more than that whatever is stored.
func readPatch(dir task.Dir, id, name string) (patchView, bool) {
	if !dir.PlainOut(name) {
		return patchView{}, false
	}
	file, err := dir.OpenOut(name)
	if err != nil {
		return patchView{}, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return patchView{}, false
	}
	read := patchReading{left: drawn}
	read.all(bufio.NewReaderSize(file, 64<<10))
	return patchView{
		excerpt: excerpt{Name: name, Raw: "/jobs/" + id + "/files/" + name, Size: info.Size(), Drawn: read.used, Cut: read.cut},
		Files:   read.reader.files,
	}, true
}

// mostPassedOver is how many bytes of binary contents one read of a patch passes over before it calls the patch cut.
const mostPassedOver = 16 << 20

// patchReading is a patch being read for the page: what it says so far, the bytes drawn, those still to draw, and the binary
// contents passed over.
type patchReading struct {
	reader     diffReader
	used, left int64
	passed     int64
	cut        bool
}

func (p *patchReading) all(lines *bufio.Reader) {
	for !p.cut {
		// A file's header is read whole enough to know it for one however little is left to draw, or binary contents would run on
		// over every file after them.
		keep := max(p.left, int64(len("diff ")))
		// No line is read further than could be drawn or passed over: one that runs on past both cuts the patch.
		line, length, more := lineUpTo(lines, keep, keep+1+max(mostPassedOver-p.passed, 0))
		if line == nil && !more {
			return
		}
		p.take(line, length)
		if !more {
			return
		}
	}
}

// take draws a line, or passes over it when it is binary contents; length is how long it is, or -1 when it runs on past what one
// read may take, which cuts the patch.
func (p *patchReading) take(line []byte, length int64) {
	binary := p.reader.inBinary && !bytes.HasPrefix(line, []byte("diff "))
	switch {
	case length < 0 && binary:
		p.cut = true
	case length < 0:
		p.draw(line)
		p.cut = true
	case binary:
		p.passOver(length)
	default:
		p.draw(line)
	}
}

func (p *patchReading) passOver(length int64) {
	p.passed += length
	if p.passed > mostPassedOver {
		p.cut = true
	}
}

func (p *patchReading) draw(line []byte) {
	if int64(len(line)) > p.left {
		p.cut = true
		if p.used > 0 {
			return
		}
		line = line[:p.left]
	}
	p.used += int64(len(line))
	p.left -= int64(len(line))
	// The patch's own line ending is the newline; a carriage return before it is the file's. The harness is untrusted and need not write
	// UTF-8; this keeps a stray byte from turning the rest of a line into mojibake.
	p.reader.read(strings.ToValidUTF8(string(bytes.TrimSuffix(line, []byte("\n"))), "\uFFFD"))
}

// lineUpTo is the next line, its ending included, with no more than most+1 of its bytes kept: the rest of a longer line is read
// past, up to readMost bytes of it. length is how long the line is, or -1 when it runs on past readMost; more says whether
// anything follows what was read.
func lineUpTo(lines *bufio.Reader, most, readMost int64) (line []byte, length int64, more bool) {
	for {
		part, err := lines.ReadSlice('\n')
		if keep := most + 1 - int64(len(line)); keep > 0 {
			line = append(line, part[:min(int64(len(part)), keep)]...)
		}
		length += int64(len(part))
		if err == bufio.ErrBufferFull && length > readMost {
			return line, -1, true
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		return line, length, err == nil
	}
}
