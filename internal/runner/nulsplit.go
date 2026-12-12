package runner

import (
	"bytes"
	"errors"
)

// mostRecord is the longest NUL-ended record the runner takes from git: a path, with what git writes beside it. A file system
// allows a few thousand bytes of path, and a tree object any number, so a longer one is a tree made to be read slowly.
const mostRecord = 64 << 10

var errLongRecord = errors.New("git wrote a path longer than the runner reads")

// nulSplitter gives each NUL-ended record written to it to take, once, looking at each byte written once. A record longer than
// mostRecord is refused, and git, its output refused, stops.
type nulSplitter struct {
	take    func(record string) error
	partial []byte
}

func (n *nulSplitter) Write(p []byte) (int, error) {
	written := len(p)
	for {
		end := bytes.IndexByte(p, 0)
		if end < 0 {
			break
		}
		record := p[:end]
		if len(n.partial) > 0 {
			record = append(n.partial, record...)
			n.partial = n.partial[:0]
		}
		if len(record) > mostRecord {
			return 0, errLongRecord
		}
		if err := n.take(string(record)); err != nil {
			return 0, err
		}
		p = p[end+1:]
	}
	if len(n.partial)+len(p) > mostRecord {
		return 0, errLongRecord
	}
	n.partial = append(n.partial, p...)
	return written, nil
}
