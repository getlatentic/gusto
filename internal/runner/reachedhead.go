package runner

import (
	"bufio"
	"bytes"
	"context"
	"strconv"
	"strings"
)

// mostHeadCommits is how many commits on HEAD's first-parent line since the turn began the runner reads to tell whether a
// version of a file was checked out, and mostReachedPaths how many paths it asks that of; past it, none is asked.
const (
	mostHeadCommits  = 256
	mostReachedPaths = 1000
)

// reachedHead is each of the entries whose first side, a version of its path the base holds, a commit on HEAD's line since the
// turn began wrote: checked out by a fast-forward, a rebase or a merge that took it in, it reached the folder. A merge that kept
// only the turn's side is on that line, and the commits it set aside are not. Paths with a line break are not asked about.
func reachedHead(ctx context.Context, g turnGit, start, now string, entries []rawEntry) (map[string]bool, error) {
	paths := askablePaths(entries)
	if len(paths) == 0 || len(paths) > mostReachedPaths || now == "" {
		return nil, nil
	}
	commits, err := headCommitsTouching(ctx, g, start, now, paths)
	if err != nil || len(commits) == 0 {
		return nil, err
	}
	written, err := versionsIn(ctx, g, commits, paths)
	if err != nil {
		return nil, err
	}
	reached := map[string]bool{}
	for _, entry := range entries {
		if written[entry.path+"\x00"+entry.object] {
			reached[entry.path] = true
		}
	}
	return reached, nil
}

// askablePaths is the entries' paths that cat-file can be asked about one to a line.
func askablePaths(entries []rawEntry) []string {
	var paths []string
	for _, entry := range entries {
		if !strings.ContainsAny(entry.path, "\n\r") {
			paths = append(paths, entry.path)
		}
	}
	return paths
}

// versionsIn is each path's version in each of the commits, as the path, a NUL, and the object.
func versionsIn(ctx context.Context, g turnGit, commits, paths []string) (map[string]bool, error) {
	var asked bytes.Buffer
	for _, commit := range commits {
		for _, path := range paths {
			asked.WriteString(commit + ":" + path + "\n")
		}
	}
	output, err := gitOut(ctx, g.env, &asked, "cat-file", "--batch-check=%(objectname)")
	if err != nil {
		return nil, err
	}
	// cat-file answers each line asked in order: the commit's version of the path, or that it is missing, which is the all-zero
	// object a deleted side has.
	written := map[string]bool{}
	none := strings.Repeat("0", len(commits[0]))
	lines := bufio.NewScanner(bytes.NewReader(output))
	for at := 0; lines.Scan(); at++ {
		version := lines.Text()
		if strings.HasSuffix(version, " missing") {
			version = none
		}
		written[paths[at%len(paths)]+"\x00"+version] = true
	}
	return written, nil
}

// headCommitsTouching is each commit on now's first-parent line, not reachable from start, that changed one of the paths, at most
// mostHeadCommits of them.
func headCommitsTouching(ctx context.Context, g turnGit, start, now string, paths []string) ([]string, error) {
	args := []string{"rev-list", "--first-parent", "--max-count=" + strconv.Itoa(mostHeadCommits), now}
	if start != "" {
		args = append(args, "^"+start)
	}
	args = append(append(args, "--"), paths...)
	output, err := gitOut(ctx, withVars(g.env, "GIT_LITERAL_PATHSPECS=1"), nil, args...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(output)), nil
}
