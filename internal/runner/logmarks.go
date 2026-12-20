package runner

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
)

// LogMarks is where each of the agent's plain HEAD and branch logs ended when a turn began, by its path in the repository: its
// length, and its last entry. Expiring old entries, as git gc does, rewrites a log shorter from the front, so the turn's entries are
// found after that last entry, wherever it now is. Every says every log was marked, none passed over for the caps.
type LogMarks struct {
	Lengths map[string]int64
	Last    map[string]string
	Every   bool
}

// mostMarkedEntry is the longest last entry a mark keeps; a log ending in a longer one is marked by its length alone.
const mostMarkedEntry = 4 << 10

// logMarks is where each of the repository's plain logs ends now.
func (a agentRepo) logMarks() LogMarks {
	logs, every := a.plainLogs()
	marks := LogMarks{Lengths: map[string]int64{}, Last: map[string]string{}, Every: every}
	for _, name := range logs {
		if info, err := a.root.Lstat(filepath.FromSlash(name)); err == nil && info.Mode().IsRegular() {
			marks.Lengths[name] = info.Size()
			if last := a.lastEntry(name); last != "" {
				marks.Last[name] = last
			}
		}
	}
	return marks
}

// lastEntry is the last whole line of the plain log at name, with its line break, when it is at most mostMarkedEntry bytes.
func (a agentRepo) lastEntry(name string) string {
	file, err := a.root.OpenFile(filepath.FromSlash(name), os.O_RDONLY|openFlags, 0)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return ""
	}
	tail := make([]byte, min(info.Size(), mostMarkedEntry+1))
	if _, err := file.ReadAt(tail, info.Size()-int64(len(tail))); err != nil && err != io.EOF {
		return ""
	}
	if tail[len(tail)-1] != '\n' {
		return ""
	}
	start := bytes.LastIndexByte(tail[:len(tail)-1], '\n')
	if start < 0 && int64(len(tail)) < info.Size() {
		return ""
	}
	return string(tail[start+1:])
}

// endIn is where the turn's entries begin in text, the log at name as it is now: after the entry that ended it at the start, found
// where it was or, when older entries were expired since, earlier. found is false when the log was not marked, or the entry is gone.
func (m LogMarks) endIn(text []byte, name string) (end int, found bool) {
	length, marked := m.Lengths[name]
	if !marked {
		return 0, false
	}
	last, kept := m.Last[name]
	if !kept {
		return int(length), length == 0 || length <= int64(len(text)) && text[length-1] == '\n'
	}
	if length <= int64(len(text)) && bytes.HasSuffix(text[:length], []byte(last)) {
		return int(length), true
	}
	at := bytes.LastIndex(text, []byte(last))
	for at > 0 && text[at-1] != '\n' {
		at = bytes.LastIndex(text[:at], []byte(last))
	}
	if at < 0 {
		return 0, false
	}
	return at + len(last), true
}

// logsMiss says whether no log names a commit as one a head moved onto, as a repository that keeps no reflog has none: then the
// logs cannot tell the commits the agent made from those it fetched. A repository that keeps its refs in a reftable has no plain
// log to look in.
func (a agentRepo) logsMiss(ctx context.Context, commit string) bool {
	if _, table := a.reftable(ctx); table {
		return false
	}
	logs, _ := a.plainLogs()
	left := int64(mostRefsFile)
	for _, name := range logs {
		text, ok := a.readPlain(name, left)
		if !ok {
			continue
		}
		left -= int64(len(text))
		// A line is the commit moved from, then the commit moved onto, each followed by a space.
		if bytes.Contains(text, []byte(" "+commit+" ")) {
			return false
		}
	}
	return true
}

// logsCut says whether the HEAD log no longer holds the entry it ended in when the turn began, or is gone, as expiring the reflog
// leaves it. A repository that keeps its refs in a reftable keeps no plain HEAD log to measure.
func (a agentRepo) logsCut(ctx context.Context, marks LogMarks) bool {
	if _, marked := marks.Lengths["logs/HEAD"]; !marked {
		return false
	}
	if _, table := a.reftable(ctx); table {
		return false
	}
	text, ok := a.readPlain("logs/HEAD", mostRefsFile)
	if !ok {
		return true
	}
	_, found := marks.endIn(text, "logs/HEAD")
	return !found
}
