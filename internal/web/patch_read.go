package web

import (
	"bufio"
	"bytes"
	"os"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// readPatch reads a patch of the record a line at a time, drawing at most drawn bytes of it. The encoded contents of a binary
// file are passed over and not counted, so an image early in the patch cannot use up what the page reads and hide the text
// changes after it.
func readPatch(dir task.Dir, id, name string) (patchView, bool) {
	if !dir.PlainOut(name) {
		return patchView{}, false
	}
	file, err := os.Open(dir.OutFile(name))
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

// patchReading is a patch being read for the page: what it says so far, the bytes drawn, and those still to draw.
type patchReading struct {
	reader     diffReader
	used, left int64
	cut        bool
}

func (p *patchReading) all(lines *bufio.Reader) {
	for !p.cut {
		line, more := lineUpTo(lines, p.left)
		if line == nil && !more {
			return
		}
		inBinary := p.reader.inBinary && !bytes.HasPrefix(line, []byte("diff "))
		if !inBinary {
			if int64(len(line)) > p.left {
				p.cut = true
				if p.used > 0 {
					return
				}
				line = line[:p.left]
			}
			p.used += int64(len(line))
			p.left -= int64(len(line))
		}
		// The harness is untrusted and need not write UTF-8; this keeps a stray byte from turning the rest of a line into mojibake.
		p.reader.read(strings.ToValidUTF8(string(bytes.TrimRight(line, "\r\n")), "�"))
		if !more {
			return
		}
	}
}

// lineUpTo is the next line, its ending included, with no more than most+1 of its bytes kept: the rest of a longer line is read
// past. more says whether anything follows it.
func lineUpTo(lines *bufio.Reader, most int64) ([]byte, bool) {
	var line []byte
	for {
		part, err := lines.ReadSlice('\n')
		if keep := most + 1 - int64(len(line)); keep > 0 {
			line = append(line, part[:min(int64(len(part)), keep)]...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		return line, err == nil
	}
}
