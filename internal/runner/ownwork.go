package runner

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
)

// mostMadeCommits is how many of the agent's own commits made before a pull are looked at one by one.
const mostMadeCommits = 128

// withOwnWorkAsTheyStarted takes the agent's own work back out of what was brought. An upstream that squash-merged the agent's
// pushed work brings a commit holding the agent's change, so the base holds it; it is the turn's, as the agent made it. Each commit
// the agent made before a pull is looked at on its own: where the base already holds its change, the change is undone there, by a
// three-way merge that leaves what others changed in the same files. Where the base does not hold it, nothing is undone.
func withOwnWorkAsTheyStarted(ctx context.Context, g turnGit, base string, end turnEnd) (string, error) {
	made := uniqueInOrder(end.made)
	if len(made) == 0 {
		return base, nil
	}
	if len(made) > mostMadeCommits {
		return "", fmt.Errorf("the agent made %d commits before a pull, more than the %d the runner reads", len(made), mostMadeCommits)
	}
	lines, err := commitLines(ctx, g.env, strings.NewReader(strings.Join(made, "\n")+"\n"), "rev-list", "--no-walk=unsorted",
		"--parents", "--ignore-missing", "--stdin")
	if err != nil {
		return "", err
	}
	// Newest first: a later commit's change is undone before an earlier one's, so each is undone from the state it left.
	slices.Reverse(lines)
	for _, line := range lines {
		// A merge's change is not one change; the commit the agent made to resolve a pull is not work a pull copied.
		if fields := strings.Fields(line); len(fields) == 2 {
			if base, err = withCommitUndone(ctx, g, base, fields[0], fields[1], end.after); err != nil {
				return "", err
			}
		}
	}
	return base, nil
}

// withCommitUndone is the base with the change the commit made from its parent undone at each path where the base holds it.
func withCommitUndone(ctx context.Context, g turnGit, base, commit, parent, after string) (string, error) {
	trees, err := gitOut(ctx, g.env, nil, "rev-parse", commit+"^{tree}", parent+"^{tree}")
	names := strings.Fields(string(trees))
	if err != nil || len(names) != 2 {
		return base, nil
	}
	copied, err := pathsCopiedIn(ctx, g, base, names[0], names[1], after)
	if err != nil || len(copied) == 0 {
		return base, err
	}
	undone, conflicted, err := mergeTree(ctx, g, base, names[1], after, names[0])
	if err != nil {
		return "", err
	}
	for _, path := range conflicted {
		if copied[path] {
			return "", fmt.Errorf("the agent's own work and what was brought change %s in ways that cannot be told apart", path)
		}
	}
	return withPathsOf(ctx, g, base, undone, copied)
}

// pathsCopiedIn is each path the commit's tree changed from its parent's that the base already holds as the commit made it: applying
// the change to the base leaves the path as it is. A path the change cannot be applied to cleanly, since the base holds it changed
// some other way, cannot be told apart, which is an error.
func pathsCopiedIn(ctx context.Context, g turnGit, base, tree, parent, after string) (map[string]bool, error) {
	made, err := g.changes(ctx, parent, tree)
	if err != nil || len(made) == 0 {
		return nil, err
	}
	applied, conflicted, err := mergeTree(ctx, g, base, tree, after, parent)
	if err != nil {
		return nil, err
	}
	conflicts := make(map[string]bool, len(conflicted))
	for _, path := range conflicted {
		conflicts[path] = true
	}
	for _, entry := range made {
		if conflicts[entry.path] {
			return nil, fmt.Errorf("the agent's own work and what was brought change %s in ways that cannot be told apart", entry.path)
		}
	}
	moved, err := g.changes(ctx, base, applied)
	if err != nil {
		return nil, err
	}
	copied := map[string]bool{}
	for _, entry := range made {
		copied[entry.path] = true
	}
	for _, entry := range moved {
		delete(copied, entry.path)
	}
	return copied, nil
}

// withPathsOf is the base with each of paths as the other tree holds it.
func withPathsOf(ctx context.Context, g turnGit, base, other string, paths map[string]bool) (string, error) {
	differing, err := g.changes(ctx, base, other)
	if err != nil {
		return "", err
	}
	var info bytes.Buffer
	for _, entry := range differing {
		if paths[entry.path] {
			// Where the other tree holds no path, git writes mode 000000, which takes it out.
			fmt.Fprintf(&info, "%s %s\t%s\x00", entry.newMode, entry.newObject, entry.path)
		}
	}
	if info.Len() == 0 {
		return base, nil
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
}

// uniqueInOrder is the names with each one's later appearances left out: a commit is in the log of the head and of its branch both.
func uniqueInOrder(names []string) []string {
	seen := make(map[string]bool, len(names))
	var unique []string
	for _, name := range names {
		if !seen[name] {
			seen[name] = true
			unique = append(unique, name)
		}
	}
	return unique
}
