package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
)

// mostRecord is the longest NUL-ended record the runner takes from git: a path, with what git writes beside it. A file system
// allows 4096 bytes of path, and a tree object any number, so a longer one is a tree made to be read slowly or held large.
const mostRecord = 8 << 10

var errLongRecord = errors.New("git wrote a path longer than the runner reads")

// nulSplitter gives each NUL-ended record written to it to take, once, looking at each byte written once; sep, when set, ends
// records in place of NUL. A record longer than mostRecord is refused, and git, its output refused, stops.
type nulSplitter struct {
	take    func(record string) error
	sep     byte
	partial []byte
}

func (n *nulSplitter) Write(p []byte) (int, error) {
	written := len(p)
	for {
		end := bytes.IndexByte(p, n.sep)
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

// mostListedBytes is how much of a commit list the runner holds: room for mostCommits commits with two parents each, and more.
const mostListedBytes = mostCommits * 256

// commitLines is each line git lists of commits, held up to mostCommits lines and mostListedBytes in all; past either, git, its
// output refused, stops, so a commit with any number of parents costs no more.
func commitLines(ctx context.Context, env []string, input io.Reader, args ...string) ([]string, error) {
	var lines []string
	held := 0
	split := &nulSplitter{sep: '\n', take: func(line string) error {
		held += len(line)
		if len(lines) >= mostCommits || held > mostListedBytes {
			return errTooManyCommits
		}
		if line != "" {
			lines = append(lines, line)
		}
		return nil
	}}
	if err := gitTo(ctx, split, env, input, args...); err != nil {
		return nil, err
	}
	return lines, split.take(string(split.partial))
}

var errTooManyCommits = fmt.Errorf("more than %d commits, or %d MB of them, to read", mostCommits, mostListedBytes>>20)
