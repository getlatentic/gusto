package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// turnEnd is where a turn's repository ended: the commit it has checked out, the ends of what was brought, and the working folder
// as a tree.
// bases, when given, says the tips are each brought commit, oldest first, each taken in as its change from the parent of the same
// place in bases. merges is each
// merge commit the agent made this turn, as it does after resolving a pull that conflicted.
type turnEnd struct {
	now    string
	tips   []string
	bases  []string
	merges []string
	// made is each commit the agent made this turn before a pull or merge, whose paths are the turn's even where what that brought
	// holds the same change.
	made []string
	// replayed is each commit a rebase made by replaying one.
	replayed map[string]bool
	after    string
	// resetOnly is whether a reset or a checkout, which moves the head and may leave the files, is all that put the head where it
	// ended: what the head holds then did not reach the folder, and a path the turn left alone is not the turn's undoing.
	resetOnly bool
	// start is the working folder as the turn found it, as a tree.
	start string
}

// turnBase is what the turn's own changes are measured from: the working folder as the turn found it, with what was brought
// merged in, less what that brought into folders the working folder ignores, with each nested repository as the turn left it
// when the turn did not touch it, and with each filtered file the agent's git holds as brought as it ends.
func turnBase(ctx context.Context, g turnGit, before Start, end turnEnd) (string, error) {
	start, err := startTree(ctx, g, before)
	if err != nil {
		return "", err
	}
	merged, err := withBrought(ctx, g, before.Head, start, end)
	if err != nil {
		return "", err
	}
	if merged, err = withoutIgnored(ctx, g, before.Tree, merged, end.after); err != nil {
		return "", err
	}
	if merged, err = withUntouchedGitlinks(ctx, g, before.Tree, merged, end.after); err != nil {
		return "", err
	}
	if merged, err = withFilteredAsTheyEnd(ctx, g, merged, end.after); err != nil {
		return "", err
	}
	if merged, err = withNormalizedAsTheyEnd(ctx, g, merged, end.after); err != nil {
		return "", err
	}
	if merged, err = withUnchangedAsTheyEnd(ctx, g, before, merged, end); err != nil {
		return "", err
	}
	end.start = start
	return withOwnWorkAsTheyStarted(ctx, g, merged, end)
}

// withUnchangedAsTheyEnd takes each path the turn's start and end hold alike as it ends, where what was brought for it never
// reached the folder: brought commits a merge that kept only the turn's side takes in change nothing the turn is said to have
// done. A brought version that was checked out, and that the turn then put back as it found it, is the turn's undoing.
func withUnchangedAsTheyEnd(ctx context.Context, g turnGit, before Start, base string, end turnEnd) (string, error) {
	found, after := before.Tree, end.after
	whole, err := g.changes(ctx, found, after)
	if err != nil {
		return "", err
	}
	changed := map[string]bool{}
	for _, entry := range whole {
		changed[entry.path] = true
	}
	own, err := g.changes(ctx, base, after)
	if err != nil {
		return "", err
	}
	own = slices.DeleteFunc(own, func(entry rawEntry) bool { return changed[entry.path] })
	if end.resetOnly && len(own) > 0 {
		return "", errors.New("a reset or checkout put the head on brought work, and the folder lacks it: whether the turn took it out is not told")
	}
	reached, err := reachedHead(ctx, g, before.Head, end.now, own)
	if err != nil {
		return "", err
	}
	var info bytes.Buffer
	for _, entry := range own {
		if !reached[entry.path] {
			// Where the end does not hold the path, git writes mode 000000, which takes it out.
			fmt.Fprintf(&info, "%s %s\t%s\x00", entry.newMode, entry.newObject, entry.path)
		}
	}
	if info.Len() == 0 {
		return base, nil
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
}

// startTree is the working folder as the turn found it, with each file its repository had committed that the runner's tree leaves
// out because the folder ignores it: without them a pull that changes one would conflict with a deletion nobody made.
func startTree(ctx context.Context, g turnGit, before Start) (string, error) {
	if before.Head == "" {
		return before.Tree, nil
	}
	entries, err := g.changes(ctx, before.Head, before.Tree, "--diff-filter=D")
	if err != nil {
		return "", err
	}
	kept, err := keptOut(ctx, g, entries)
	if err != nil || len(kept) == 0 {
		return before.Tree, err
	}
	var info bytes.Buffer
	for _, entry := range kept {
		fmt.Fprintf(&info, "%s %s\t%s\x00", entry.mode, entry.object, entry.path)
	}
	return treeWith(ctx, g, before.Tree, &info, "update-index", "-z", "--index-info")
}

// keptOut is each of the files the agent's repository had committed and the runner's tree lacks that nobody deleted: the folder
// ignores it, a sparse checkout leaves it out, or it is a submodule never checked out, whose folder holds no repository to stage.
func keptOut(ctx context.Context, g turnGit, missing []rawEntry) ([]rawEntry, error) {
	ignored, err := ignoredOf(ctx, g, entryPaths(missing))
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for _, entry := range missing {
		paths[entry.path] = true
	}
	sparse, err := skipWorktree(ctx, g, paths)
	if err != nil {
		return nil, err
	}
	var kept []rawEntry
	for _, entry := range missing {
		if ignored[entry.path] || sparse[entry.path] || entry.mode == "160000" {
			kept = append(kept, entry)
		}
	}
	return kept, nil
}

// withBrought merges each brought commit into the start, three ways, as git merges: an earlier turn's edit stays, and so does a
// file the turn did not touch. A file the merge conflicts on is as the agent resolved it.
// When the head is itself brought, as a rebasing pull onto history upstream rewrote leaves it, it is merged as a change from the
// start's commit, so what the rewrite dropped is the pull's and not the turn's.
func withBrought(ctx context.Context, g turnGit, head, start string, end turnEnd) (string, error) {
	g.env = withVars(g.env, "GIT_AUTHOR_NAME=gusto", "GIT_AUTHOR_EMAIL=runner@gusto.invalid", "GIT_COMMITTER_NAME=gusto",
		"GIT_COMMITTER_EMAIL=runner@gusto.invalid", "GIT_AUTHOR_DATE=@0 +0000", "GIT_COMMITTER_DATE=@0 +0000")
	merged, err := gitLine(ctx, g.env, append([]string{"commit-tree", start, "-m", "start"}, parentOf(head)...)...)
	if err != nil {
		return "", err
	}
	if end.bases != nil {
		return withPicked(ctx, g, merged, start, end)
	}
	if err := droppedByRebase(ctx, g, head, end); err != nil {
		return "", err
	}
	tree, first := start, merged
	for _, tip := range end.tips {
		if tip, err = mergeable(ctx, g, head, tip, end.now, merged); err != nil {
			return "", err
		}
		if tree, err = takeIn(ctx, g, merged, tip, "", first, end); err != nil {
			return "", fmt.Errorf("merging in %s: %w", tip, err)
		}
		if merged, err = gitLine(ctx, g.env, "commit-tree", tree, "-p", merged, "-p", tip, "-m", "brought"); err != nil {
			return "", err
		}
	}
	return tree, nil
}

// droppedByRebase is an error when the turn ended above a brought tip and the head the turn began on held a commit the end lacks
// and holds no replay of: an upstream that rewrote history dropped it, and the base, which merges the tip into the start, would
// keep what it held and show its removal as the turn's. Nothing tells that from the agent dropping a commit of its own.
func droppedByRebase(ctx context.Context, g turnGit, head string, end turnEnd) error {
	// A turn that ended on the tip itself is merged as a change from the start, which takes the dropped commit out of the base.
	if head == "" || end.now == "" || end.now == head || slices.Contains(end.tips, end.now) {
		return nil
	}
	if below, err := anyTipBelow(ctx, g, end); err != nil || !below {
		return err
	}
	output, err := gitOut(ctx, g.env, nil, "cherry", end.now, head)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(output), "\n") {
		if strings.HasPrefix(line, "+") {
			return fmt.Errorf("%w: a commit of the start was left out by a rebase", errTellApart)
		}
	}
	return nil
}

// anyTipBelow is whether the turn's end holds a brought tip.
func anyTipBelow(ctx context.Context, g turnGit, end turnEnd) (bool, error) {
	for _, tip := range end.tips {
		_, err := gitOut(ctx, g.env, nil, "merge-base", "--is-ancestor", tip, end.now)
		if err == nil {
			return true, nil
		}
		if !exitedWith(err, 1) {
			return false, err
		}
	}
	return false, nil
}

// withPicked takes each brought commit into the start as the change it makes to its base, as cherry-pick does, so the agent's own
// commits beneath it stay out of the base.
func withPicked(ctx context.Context, g turnGit, merged, start string, end turnEnd) (string, error) {
	tree := start
	for at, pick := range end.tips {
		parent := end.bases[at]
		for _, pair := range [][2]string{{merged, pick}, {parent, pick}, {parent, merged}} {
			if pair[0] == "" {
				continue
			}
			if err := g.filesFit(ctx, pair[0], pair[1]); err != nil {
				return "", err
			}
		}
		var err error
		if tree, err = takeIn(ctx, g, merged, pick, parent, "", end); err != nil {
			return "", fmt.Errorf("taking in %s: %w", pick, err)
		}
		if merged, err = gitLine(ctx, g.env, "commit-tree", tree, "-p", merged, "-m", "picked"); err != nil {
			return "", err
		}
	}
	return tree, nil
}

func parentOf(head string) []string {
	if head == "" {
		return nil
	}
	return []string{"-p", head}
}

// mostMergeBases is the most merge bases a brought tip may have with what is merged so far. Git merges more than one into a base of
// its own first, reading commits further back that the size checks do not see, so a turn with more is not told apart.
const mostMergeBases = 1

// mergeable is the commit to merge for a brought tip, once every file git would read whole to merge it is known to fit: the tip, or,
// when the turn ended on it, its tree as a child of the start's commit, so it merges as a change from where the turn began.
func mergeable(ctx context.Context, g turnGit, head, tip, now, merged string) (string, error) {
	var err error
	if tip == now && head != "" {
		if tip, err = gitLine(ctx, g.env, "commit-tree", tip+"^{tree}", "-p", head, "-m", "brought onto the start"); err != nil {
			return "", err
		}
	}
	bases, err := mergeBases(ctx, g, merged, tip)
	if err != nil {
		return "", err
	}
	pairs := [][2]string{{merged, tip}}
	if head != "" {
		pairs = append(pairs, [2]string{head, tip})
	}
	for _, base := range bases {
		pairs = append(pairs, [2]string{base, tip}, [2]string{base, merged})
	}
	for _, pair := range pairs {
		if err := g.filesFit(ctx, pair[0], pair[1]); err != nil {
			return "", err
		}
	}
	return tip, nil
}

// mergeBases is each commit git takes as the base of merging two, which it reads as a third side.
func mergeBases(ctx context.Context, g turnGit, one, other string) ([]string, error) {
	output, err := gitOut(ctx, g.env, nil, "merge-base", "--all", one, other)
	if exitedWith(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	bases := strings.Fields(string(output))
	if len(bases) > mostMergeBases {
		return nil, fmt.Errorf("a brought commit has %d merge bases, more than %d", len(bases), mostMergeBases)
	}
	return bases, nil
}

// withUntouchedGitlinks gives the base each nested repository's gitlink as the turn ended, where the turn found it so: a pull
// moves a gitlink, or adds one, without checking the nested repository out, so the base would otherwise show the turn moving it
// back or deleting it.
func withUntouchedGitlinks(ctx context.Context, g turnGit, found, base, after string) (string, error) {
	differ, err := gitlinkChanges(ctx, g, base, after)
	if err != nil || len(differ) == 0 {
		return base, err
	}
	byTurn, err := gitlinkChanges(ctx, g, found, after)
	if err != nil {
		return "", err
	}
	var info bytes.Buffer
	for path, entry := range differ {
		if _, touched := byTurn[path]; touched {
			continue
		}
		if strings.Trim(entry.newObject, "0") == "" {
			fmt.Fprintf(&info, "0 %s\t%s\x00", entry.newObject, path)
		} else {
			fmt.Fprintf(&info, "%s %s\t%s\x00", entry.newMode, entry.newObject, path)
		}
	}
	if info.Len() == 0 {
		return base, nil
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
}

// gitlinkChanges is each gitlink that differs between two trees, as it is in the second.
func gitlinkChanges(ctx context.Context, g turnGit, from, to string) (map[string]rawEntry, error) {
	entries, err := g.changes(ctx, from, to)
	if err != nil {
		return nil, err
	}
	changes := map[string]rawEntry{}
	for _, entry := range entries {
		if entry.mode == "160000" || entry.newMode == "160000" {
			changes[entry.path] = entry
		}
	}
	return changes, nil
}

// treeWith is a tree changed by an update-index command reading input, made in an index of its own. update-index will not run
// without a working tree, though it reads none of it here, so it is given an empty one of the runner's own.
func treeWith(ctx context.Context, g turnGit, tree string, input io.Reader, update ...string) (string, error) {
	empty := filepath.Join(objectsOf(g.dir), "empty")
	if err := os.MkdirAll(empty, 0o700); err != nil {
		return "", err
	}
	env := withVars(g.env, "GIT_INDEX_FILE="+filepath.Join(objectsOf(g.dir), "base-index"), "GIT_WORK_TREE="+empty)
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
