package runner

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// mostLineCommits is how many commits on HEAD's first-parent line since the turn began the runner reads to tell whether a version
// of a file was checked out; past it, it cannot tell, and writes no turn.patch.
const mostLineCommits = 4096

var errLongHeadLine = errors.New("HEAD moved through more commits than the runner reads")

// reachedHead is each of the entries whose first side, a version of its path the base holds, a commit on HEAD's line since the
// turn began wrote: checked out by a fast-forward, a rebase or a merge that took it in, it reached the folder. A merge that kept
// only the turn's side is on that line, and the commits it set aside are not. Each commit is compared with its first parent, so
// the cost is what those commits changed, not how many paths are asked about.
func reachedHead(ctx context.Context, g turnGit, start, now string, entries []rawEntry) (map[string]bool, error) {
	if len(entries) == 0 || now == "" {
		return nil, nil
	}
	asked := map[string]string{}
	for _, entry := range entries {
		asked[entry.path] = entry.object
	}
	lines, err := headLine(ctx, g, start, now)
	if err != nil || len(lines) == 0 {
		return nil, err
	}
	written := &lineVersions{asked: asked, reached: map[string]bool{}}
	written.take = written.field
	if err := gitTo(ctx, written, g.env, strings.NewReader(strings.Join(lines, "\n")+"\n"), "diff-tree", "--stdin", "-r", "-z",
		"--no-renames", "--root"); err != nil {
		return nil, err
	}
	return written.reached, nil
}

// headLine is each commit on now's first-parent line not reachable from start, with its first parent when it has one, as
// diff-tree --stdin takes them.
func headLine(ctx context.Context, g turnGit, start, now string) ([]string, error) {
	args := []string{"rev-list", "--first-parent", "--parents", "--max-count=" + strconv.Itoa(mostLineCommits+1), now}
	if start != "" {
		args = append(args, "^"+start)
	}
	output, err := gitOut(ctx, g.env, nil, args...)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			lines = append(lines, strings.Join(fields[:min(len(fields), 2)], " "))
		}
	}
	if len(lines) > mostLineCommits {
		return nil, errLongHeadLine
	}
	return lines, nil
}

// lineVersions reads `diff-tree --stdin -r -z` output: for each commit, its name, then a ":mode mode object object status" field and
// the path for each file it changed, each ended by NUL. It keeps each asked path whose asked version a commit wrote.
type lineVersions struct {
	nulSplitter
	asked   map[string]string
	reached map[string]bool
	meta    string
}

func (l *lineVersions) field(field string) error {
	if strings.HasPrefix(field, ":") && l.meta == "" {
		l.meta = field
		return nil
	}
	if l.meta == "" {
		// A commit's name, which starts its changes.
		return nil
	}
	meta := strings.Fields(l.meta)
	l.meta = ""
	if want, found := l.asked[field]; found && len(meta) == 5 && meta[3] == want {
		l.reached[field] = true
	}
	return nil
}
