package runner

import (
	"bytes"
	"context"
	"errors"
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
	parents := map[string]string{}
	for _, line := range lines {
		if fields := strings.Fields(line); len(fields) == 2 {
			parents[fields[0]] = fields[1]
		}
	}
	// A commit's change is looked at again from an earlier own commit at most once per commit on the whole, so what is read stays
	// linear in the commits however they conflict.
	retries := mostMadeCommits
	replays := replaysOfBrought(ctx, g, parents, end)
	for _, line := range lines {
		// A merge's change is not one change; the commit the agent made to resolve a pull is not work a pull copied.
		if fields := strings.Fields(line); len(fields) == 2 && !replays[fields[0]] {
			if base, err = withCommitUndone(ctx, g, base, end.start, fields[0], parents, end.after, &retries); err != nil {
				return "", err
			}
		}
	}
	return base, nil
}

// withCommitUndone is the base with the change the commit made undone at each path where the base holds it. The change is the
// commit's from its parent. Where the base holds none of the agent's earlier commits that the parent holds, and so lacks what the
// change builds on, it is the change from the agent's commit before that, and so on back through the agent's own commits.
func withCommitUndone(ctx context.Context, g turnGit, base, start, commit string, parents map[string]string, after string, retries *int) (string, error) {
	tree, err := treeOfCommit(ctx, g, commit)
	if err != nil || tree == "" {
		return base, err
	}
	for from, seen := parents[commit], 0; from != "" && seen <= mostMadeCommits; seen++ {
		parentTree, err := treeOfCommit(ctx, g, from)
		if err != nil || parentTree == "" {
			return base, err
		}
		undone, err := undoChange(ctx, g, base, start, tree, parentTree, after)
		if errors.Is(err, errTellApart) && parents[from] != "" && *retries > 0 {
			*retries--
			from = parents[from]
			continue
		}
		return undone, err
	}
	return base, nil
}

// undoChange is the base with the change from the parent tree to the tree undone at each path where the base holds it.
func undoChange(ctx context.Context, g turnGit, base, start, tree, parentTree, after string) (string, error) {
	copied, err := pathsCopiedIn(ctx, g, base, tree, parentTree, after)
	if err != nil || len(copied) == 0 {
		return base, err
	}
	copied, err = withoutHeldByStart(ctx, g, start, tree, parentTree, after, copied)
	if err != nil || len(copied) == 0 {
		return base, err
	}
	undone, conflicted, err := mergeTree(ctx, g, base, parentTree, after, tree)
	if err != nil {
		return "", err
	}
	for _, path := range conflicted {
		if copied[path] {
			return "", fmt.Errorf("%w: %s", errTellApart, path)
		}
	}
	return withPathsOf(ctx, g, base, undone, copied)
}

// withoutHeldByStart is the copied paths less those whose change the start folder already held, which the turn did not make and no
// pull copied. A path left that the start edited otherwise has the start's own edit in it, which undoing the commit's change there
// would take with it, so it cannot be told apart.
func withoutHeldByStart(ctx context.Context, g turnGit, start, tree, parentTree, after string, copied map[string]bool) (map[string]bool, error) {
	held, err := pathsCopiedIn(ctx, g, start, tree, parentTree, after)
	if err != nil && !errors.Is(err, errTellApart) {
		return nil, err
	}
	for path := range held {
		delete(copied, path)
	}
	if len(copied) == 0 {
		return copied, nil
	}
	return copied, startEdited(ctx, g, start, parentTree, copied)
}

// errTellApart is that the agent's own work and what was brought change a path in ways that cannot be told apart.
var errTellApart = errors.New("the agent's own work and what was brought change a path in ways that cannot be told apart")

// treeOfCommit is the tree a commit holds, or nothing when the commit is not there.
func treeOfCommit(ctx context.Context, g turnGit, commit string) (string, error) {
	out, err := gitOut(ctx, g.env, nil, "rev-parse", commit+"^{tree}")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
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
			return nil, fmt.Errorf("%w: %s", errTellApart, entry.path)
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

// startEdited is an error naming a path of copied that the start differs from the parent tree at.
func startEdited(ctx context.Context, g turnGit, start, parentTree string, copied map[string]bool) error {
	edited, err := g.changes(ctx, parentTree, start)
	if err != nil {
		return err
	}
	for _, entry := range edited {
		if copied[entry.path] {
			return fmt.Errorf("%w: %s", errTellApart, entry.path)
		}
	}
	return nil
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

// mostReplayChecks is how many times git is asked whether a commit of the agent's replays a brought one, over the whole turn.
const mostReplayChecks = 256

// replaysOfBrought is each commit a rebase made by replaying one, whose change is the same as that of a commit a tip took in: a commit
// that was pulled and replayed is the pull's and not the agent's work. A turn with more commits and tips than can be asked about is
// told of none.
func replaysOfBrought(ctx context.Context, g turnGit, made map[string]string, end turnEnd) map[string]bool {
	replays := map[string]bool{}
	if len(end.replayed)*len(end.tips) > mostReplayChecks {
		return replays
	}
	for commit := range made {
		if !end.replayed[commit] {
			continue
		}
		for _, tip := range end.tips {
			lines, err := commitLines(ctx, g.env, nil, "rev-list", mostListed(), "--left-right", "--cherry-mark", commit+"..."+tip)
			if err == nil && slices.Contains(lines, "="+commit) {
				replays[commit] = true
			}
		}
	}
	return replays
}
