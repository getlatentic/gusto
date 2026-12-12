package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// turnBase is what the turn's own changes are measured from: the working folder as the turn found it, with what was brought
// merged in, less what that brought into folders the working folder ignores.
func turnBase(ctx context.Context, dir task.Dir, env []string, before Start, tips []string, after string, most int64) (string, error) {
	start, err := startTree(ctx, dir, env, before)
	if err != nil {
		return "", err
	}
	merged, err := withBrought(ctx, env, before.Head, start, tips, most)
	if err != nil {
		return "", err
	}
	return withoutIgnored(ctx, dir, env, before.Tree, merged, after)
}

// startTree is the working folder as the turn found it, with each file its repository had committed that the runner's tree leaves
// out because the folder ignores it: without them a pull that changes one would conflict with a deletion nobody made.
func startTree(ctx context.Context, dir task.Dir, env []string, before Start) (string, error) {
	if before.Head == "" {
		return before.Tree, nil
	}
	raw, err := gitOut(ctx, env, nil, "diff-tree", "-r", "-z", "--no-renames", "--diff-filter=D", before.Head, before.Tree)
	if err != nil {
		return "", err
	}
	entries := rawEntries(raw)
	ignored, err := ignoredOf(ctx, dir, env, entryPaths(entries))
	if err != nil || len(ignored) == 0 {
		return before.Tree, err
	}
	var info bytes.Buffer
	for _, entry := range entries {
		if ignored[entry.path] {
			fmt.Fprintf(&info, "%s %s\t%s\x00", entry.mode, entry.object, entry.path)
		}
	}
	return treeWith(ctx, dir, env, before.Tree, &info, "update-index", "-z", "--index-info")
}

// withBrought merges each brought commit into the start, three ways, as git merges: an earlier turn's edit stays, and so does a
// file the turn did not touch. A merge that conflicts is not guessed at.
func withBrought(ctx context.Context, env []string, head, start string, tips []string, most int64) (string, error) {
	env = withVars(env, "GIT_AUTHOR_NAME=gusto", "GIT_AUTHOR_EMAIL=runner@gusto.invalid", "GIT_COMMITTER_NAME=gusto",
		"GIT_COMMITTER_EMAIL=runner@gusto.invalid", "GIT_AUTHOR_DATE=@0 +0000", "GIT_COMMITTER_DATE=@0 +0000")
	parent := []string{}
	if head != "" {
		parent = []string{"-p", head}
	}
	merged, err := gitLine(ctx, env, append([]string{"commit-tree", start, "-m", "start"}, parent...)...)
	if err != nil {
		return "", err
	}
	tree := start
	for _, tip := range tips {
		if err := filesFit(ctx, env, most, merged, tip); err != nil {
			return "", err
		}
		if head != "" {
			if err := filesFit(ctx, env, most, head, tip); err != nil {
				return "", err
			}
		}
		if tree, err = gitLine(ctx, env, "merge-tree", "--write-tree", "--no-messages", "--allow-unrelated-histories", merged, tip); err != nil {
			return "", fmt.Errorf("merging in %s: %w", tip, err)
		}
		if merged, err = gitLine(ctx, env, "commit-tree", tree, "-p", merged, "-p", tip, "-m", "brought"); err != nil {
			return "", err
		}
	}
	return tree, nil
}

// withoutIgnored takes out of the base each file that the end of the turn lacks because the working folder ignores it, and that the
// turn did not find there: the runner's trees leave ignored files out, so a file a pull brought into an ignored folder would read as
// one the turn deleted. A file the turn found and deleted stays deleted, ignored or not.
func withoutIgnored(ctx context.Context, dir task.Dir, env []string, found, base, after string) (string, error) {
	gone, err := deletedPaths(ctx, env, base, after)
	if err != nil || len(gone) == 0 {
		return base, err
	}
	deletedByTurn, err := deletedPaths(ctx, env, found, after)
	if err != nil {
		return "", err
	}
	byTurn := map[string]bool{}
	for _, path := range deletedByTurn {
		byTurn[path] = true
	}
	gone = slices.DeleteFunc(gone, func(path string) bool { return byTurn[path] })
	ignored, err := ignoredOf(ctx, dir, env, gone)
	if err != nil || len(ignored) == 0 {
		return base, err
	}
	var paths bytes.Buffer
	for path := range ignored {
		paths.WriteString(path + "\x00")
	}
	return treeWith(ctx, dir, env, base, &paths, "update-index", "-z", "--force-remove", "--stdin")
}

// deletedPaths is each path in from that to lacks.
func deletedPaths(ctx context.Context, env []string, from, to string) ([]string, error) {
	output, err := gitOut(ctx, env, nil, "diff", "--name-only", "-z", "--no-renames", "--diff-filter=D", from, to)
	return splitNul(output), err
}

// ignoredOf is each of the paths the working folder's ignore files match as the turn ends.
func ignoredOf(ctx context.Context, dir task.Dir, env []string, paths []string) (map[string]bool, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	input := strings.Join(paths, "\x00") + "\x00"
	env = withVars(env, "GIT_WORK_TREE="+workingFolderOf(dir))
	output, err := gitOut(ctx, env, strings.NewReader(input), "-C", dir.WorkingFolder(), "check-ignore", "--no-index", "-z", "--stdin")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		// check-ignore says it matched nothing by exiting 1.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ignored := map[string]bool{}
	for _, path := range splitNul(output) {
		ignored[path] = true
	}
	return ignored, nil
}

// treeWith is a tree changed by an update-index command reading input, made in an index of its own. update-index will not run
// without a working tree, though it reads none of it here, so it is given an empty one of the runner's own.
func treeWith(ctx context.Context, dir task.Dir, env []string, tree string, input io.Reader, update ...string) (string, error) {
	empty := filepath.Join(objectsOf(dir), "empty")
	if err := os.MkdirAll(empty, 0o700); err != nil {
		return "", err
	}
	env = withVars(env, "GIT_INDEX_FILE="+filepath.Join(objectsOf(dir), "base-index"), "GIT_WORK_TREE="+empty)
	if _, err := gitOut(ctx, env, nil, "read-tree", tree); err != nil {
		return "", err
	}
	if _, err := gitOut(ctx, env, input, update...); err != nil {
		return "", err
	}
	return gitLine(ctx, env, "write-tree")
}

// rawEntry is one file of `git diff-tree -r -z` output: as it was on the first side, and is on the second.
type rawEntry struct{ mode, object, newMode, newObject, path string }

// rawEntries reads `git diff-tree -r -z` output: a ":mode mode object object status" field, then the path, each ended by NUL.
func rawEntries(raw []byte) []rawEntry {
	fields := splitNul(raw)
	var entries []rawEntry
	for i := 0; i+1 < len(fields); i += 2 {
		meta := strings.Fields(strings.TrimPrefix(fields[i], ":"))
		if len(meta) == 5 {
			entries = append(entries, rawEntry{mode: meta[0], object: meta[2], newMode: meta[1], newObject: meta[3], path: fields[i+1]})
		}
	}
	return entries
}

func entryPaths(entries []rawEntry) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.path)
	}
	return paths
}

func splitNul(output []byte) []string {
	text := strings.TrimSuffix(string(output), "\x00")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\x00")
}

// withVars is env with more variables, never writing into env's own array.
func withVars(env []string, vars ...string) []string {
	return append(slices.Clip(env), vars...)
}
