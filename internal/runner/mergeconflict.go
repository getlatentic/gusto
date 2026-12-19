package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// mostConflicts is how many files one merge into the base may conflict on and still be resolved as the agent resolved them.
const mostConflicts = 1000

// takeIn merges tip into merged, three ways, from base when one is given, else from where they meet, and gives the tree. A file
// the merge conflicts on is taken as the agent resolved it: as its merge commit naming tip holds it, or as the turn ends when it
// committed none. Resolving a pull's conflict is part of taking the pull in, so it is not shown as the turn's change.
func takeIn(ctx context.Context, g turnGit, merged, tip, base, first string, end turnEnd) (string, error) {
	tree, conflicted, err := mergeTree(ctx, g, merged, tip, end.after, base)
	if err != nil || len(conflicted) == 0 {
		return tree, err
	}
	if first != merged {
		if tree, conflicted, err = withNewestOfTips(ctx, g, tree, conflicted, mergedTips{merged: merged, tip: tip, base: base, first: first}, end.after); err != nil || len(conflicted) == 0 {
			return tree, err
		}
	}
	if len(conflicted) > mostConflicts {
		return "", fmt.Errorf("merging in %s conflicts on %d files, more than %d", tip, len(conflicted), mostConflicts)
	}
	return asResolved(ctx, g, tree, merged, tip, end, conflicted)
}

// asResolved takes each conflicted path as the agent resolved it, except those the turn restored, which are as the tip holds them.
func asResolved(ctx context.Context, g turnGit, tree, merged, tip string, end turnEnd, conflicted []string) (string, error) {
	resolution := resolutionOf(ctx, g, tip, end)
	restored, err := restoredAbsent(ctx, g, merged, resolution, conflicted)
	if err != nil {
		return "", err
	}
	if len(restored) > 0 {
		if tree, err = withVersionsFrom(ctx, g, tree, tip, restored); err != nil {
			return "", err
		}
		conflicted = slices.DeleteFunc(conflicted, func(path string) bool { return slices.Contains(restored, path) })
	}
	if len(conflicted) == 0 {
		return tree, nil
	}
	return withVersionsFrom(ctx, g, tree, resolution, conflicted)
}

// restoredAbsent is each conflicted path the tree merged into lacks, since the folder had lost the file before the turn, and that the
// resolution holds, since the turn put it back: git's own merge saw the file in the folder and did not conflict, so what the pull
// brought is the tip's version, and the turn's change is what the end holds beyond it.
func restoredAbsent(ctx context.Context, g turnGit, merged, resolution string, conflicted []string) ([]string, error) {
	held := func(tree string) (map[string]bool, error) {
		listed, err := gitOut(ctx, withVars(g.env, "GIT_LITERAL_PATHSPECS=1"), nil,
			append([]string{"ls-tree", "-z", "--name-only", "--full-tree", tree, "--"}, conflicted...)...)
		if err != nil {
			return nil, err
		}
		names := map[string]bool{}
		for _, name := range strings.Split(string(listed), "\x00") {
			names[name] = true
		}
		return names, nil
	}
	before, err := held(merged)
	if err != nil {
		return nil, err
	}
	after, err := held(resolution)
	if err != nil {
		return nil, err
	}
	var restored []string
	for _, path := range conflicted {
		if !before[path] && after[path] {
			restored = append(restored, path)
		}
	}
	return restored, nil
}

// mergedTips is a brought commit being merged into what the earlier ones made: merged is that so far, tip the commit, base the
// commit they are merged from when one is given, and first the commit the merges began from.
type mergedTips struct{ merged, tip, base, first string }

// withNewestOfTips settles a conflict between brought commits, which no agent resolved: a file that conflicts with what an earlier
// tip brought and not with the start, first, which is the commit the merges began from, is as the merges so far hold it, since the
// tips come newest first and the newest is what upstream holds now, as after upstream rewrote a commit that was pulled; what the
// start held in the file stays. It gives the tree and the files left that conflict with the start itself, which are as the agent
// resolved them.
func withNewestOfTips(ctx context.Context, g turnGit, tree string, conflicted []string, at mergedTips, after string) (string, []string, error) {
	if at.first == "" {
		return tree, conflicted, nil
	}
	_, alone, err := mergeTree(ctx, g, at.first, at.tip, after, at.base)
	if err != nil {
		return "", nil, err
	}
	var between, rest []string
	for _, path := range conflicted {
		if slices.Contains(alone, path) {
			rest = append(rest, path)
		} else {
			between = append(between, path)
		}
	}
	if len(between) == 0 {
		return tree, conflicted, nil
	}
	tree, err = withVersionsFrom(ctx, g, tree, at.merged, between)
	return tree, rest, err
}

// mergeTree merges tip into merged and gives the tree and each file it conflicts on. The runner's trees hold files as git cleans
// them, with the line endings and filters the folder's attributes ask for, and commits may hold them otherwise, so the merge
// renormalizes, reading attributes as the end tree holds them: from objects, not from files in the folder.
func mergeTree(ctx context.Context, g turnGit, merged, tip, after, base string) (string, []string, error) {
	// Git refuses to renormalize in a repository with no work tree, so it is given an empty one of the runner's.
	empty := filepath.Join(objectsOf(g.dir), "empty")
	if err := os.MkdirAll(empty, 0o700); err != nil {
		return "", nil, err
	}
	env := withVars(g.env, "GIT_ATTR_SOURCE="+after, "GIT_WORK_TREE="+empty)
	args := []string{"merge-tree", "--write-tree", "-z", "--no-messages", "--allow-unrelated-histories", "-X", "renormalize"}
	if base != "" {
		args = append(args, "--merge-base="+base)
	}
	output, err := gitOut(ctx, env, nil, append(args, merged, tip)...)
	if err != nil && !exitedWith(err, 1) {
		return "", nil, err
	}
	tree, conflicted := conflictsIn(output)
	if tree == "" || exitedWith(err, 1) && len(conflicted) == 0 {
		return "", nil, fmt.Errorf("merge-tree gave no tree: %v", err)
	}
	return tree, conflicted, nil
}

// conflictsIn reads merge-tree -z output: the tree, then an entry for each stage of each conflicted file, then an empty field.
func conflictsIn(output []byte) (string, []string) {
	fields := strings.Split(string(output), "\x00")
	var conflicted []string
	seen := map[string]bool{}
	for _, field := range fields[1:] {
		if field == "" {
			break
		}
		if _, path, ok := strings.Cut(field, "\t"); ok && !seen[path] {
			seen[path] = true
			conflicted = append(conflicted, path)
		}
	}
	return objectName(fields[0]), conflicted
}

// resolutionOf is the commit or tree holding how the agent resolved merging tip: its merge commit naming tip as a parent, else
// the turn's end.
func resolutionOf(ctx context.Context, g turnGit, tip string, end turnEnd) string {
	if len(end.merges) == 0 {
		return end.after
	}
	// One git process reads every merge's parents, however many merges the agent's log names.
	lines, err := commitLines(ctx, g.env, strings.NewReader(strings.Join(end.merges, "\n")+"\n"), "rev-list", "--no-walk=unsorted",
		"--parents", "--ignore-missing", "--stdin")
	if err != nil {
		return end.after
	}
	for _, line := range lines {
		if parents := strings.Fields(line); len(parents) > 2 && slices.Contains(parents[2:], tip) {
			return parents[0]
		}
	}
	return end.after
}

// withVersionsFrom gives the tree with each of the paths as source holds it, removed where source has none.
func withVersionsFrom(ctx context.Context, g turnGit, tree, source string, paths []string) (string, error) {
	listed, err := gitOut(ctx, withVars(g.env, "GIT_LITERAL_PATHSPECS=1"), nil,
		append([]string{"ls-tree", "-z", "--full-tree", source, "--"}, paths...)...)
	if err != nil {
		return "", err
	}
	var info bytes.Buffer
	held := map[string]bool{}
	for _, entry := range strings.Split(string(listed), "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		if fields := strings.Fields(meta); ok && len(fields) == 3 {
			fmt.Fprintf(&info, "%s %s\t%s\x00", fields[0], fields[2], path)
			held[path] = true
		}
	}
	none := strings.Repeat("0", len(tree))
	for _, path := range paths {
		if !held[path] {
			fmt.Fprintf(&info, "0 %s\t%s\x00", none, path)
		}
	}
	return treeWith(ctx, g, tree, &info, "update-index", "-z", "--index-info")
}
