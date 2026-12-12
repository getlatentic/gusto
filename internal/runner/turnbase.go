package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// turnEnd is where a turn's repository ended: the commit it has checked out, the ends of what was brought, and the working folder
// as a tree.
type turnEnd struct {
	now   string
	tips  []string
	after string
}

// turnBase is what the turn's own changes are measured from: the working folder as the turn found it, with what was brought
// merged in, less what that brought into folders the working folder ignores, and with each nested repository as the turn left it
// when the turn did not touch it.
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
	return withUnchangedAsTheyEnd(ctx, g, before.Tree, merged, end.after)
}

// withUnchangedAsTheyEnd takes each path the turn's start and end hold alike as it ends, so the turn's own changes never name a
// path the whole difference does not: brought commits that never reached the folder, as a merge that kept only the turn's side
// takes in, change nothing the turn is said to have done.
func withUnchangedAsTheyEnd(ctx context.Context, g turnGit, found, base, after string) (string, error) {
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
	var info bytes.Buffer
	for _, entry := range own {
		if !changed[entry.path] {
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

// mergeTree merges tip into merged, three ways. The runner's trees hold files as git cleans them, with the line endings and
// filters the folder's attributes ask for, and commits may hold them otherwise, so the merge renormalizes, reading attributes as
// the end tree holds them: from objects, not from files in the folder.
func mergeTree(ctx context.Context, g turnGit, merged, tip, after string) (string, error) {
	// Git refuses to renormalize in a repository with no work tree, so it is given an empty one of the runner's.
	empty := filepath.Join(objectsOf(g.dir), "empty")
	if err := os.MkdirAll(empty, 0o700); err != nil {
		return "", err
	}
	env := withVars(g.env, "GIT_ATTR_SOURCE="+after, "GIT_WORK_TREE="+empty)
	return gitLine(ctx, env, "merge-tree", "--write-tree", "--no-messages", "--allow-unrelated-histories", "-X", "renormalize",
		merged, tip)
}

// withBrought merges each brought commit into the start, three ways, as git merges: an earlier turn's edit stays, and so does a
// file the turn did not touch. A merge that conflicts is not guessed at.
// When the head is itself brought, as a rebasing pull onto history upstream rewrote leaves it, it is merged as a change from the
// start's commit, so what the rewrite dropped is the pull's and not the turn's.
func withBrought(ctx context.Context, g turnGit, head, start string, end turnEnd) (string, error) {
	g.env = withVars(g.env, "GIT_AUTHOR_NAME=gusto", "GIT_AUTHOR_EMAIL=runner@gusto.invalid", "GIT_COMMITTER_NAME=gusto",
		"GIT_COMMITTER_EMAIL=runner@gusto.invalid", "GIT_AUTHOR_DATE=@0 +0000", "GIT_COMMITTER_DATE=@0 +0000")
	merged, err := gitLine(ctx, g.env, append([]string{"commit-tree", start, "-m", "start"}, parentOf(head)...)...)
	if err != nil {
		return "", err
	}
	tree := start
	for _, tip := range end.tips {
		if tip, err = mergeable(ctx, g, head, tip, end.now, merged); err != nil {
			return "", err
		}
		if tree, err = mergeTree(ctx, g, merged, tip, end.after); err != nil {
			return "", fmt.Errorf("merging in %s: %w", tip, err)
		}
		if merged, err = gitLine(ctx, g.env, "commit-tree", tree, "-p", merged, "-p", tip, "-m", "brought"); err != nil {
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

// withoutIgnored takes out of the base each file that the end of the turn lacks because the working folder ignores it or a sparse
// checkout leaves it out, and that the turn did not find there: the runner's trees hold neither, so a file a pull brought into an
// ignored folder, or outside the checkout, would read as one the turn deleted. A file the turn found and deleted stays deleted.
func withoutIgnored(ctx context.Context, g turnGit, found, base, after string) (string, error) {
	gone, err := deletedPaths(ctx, g, base, after)
	if err != nil || len(gone) == 0 {
		return base, err
	}
	deletedByTurn, err := deletedPaths(ctx, g, found, after)
	if err != nil {
		return "", err
	}
	byTurn := map[string]bool{}
	for _, path := range deletedByTurn {
		byTurn[path] = true
	}
	gone = slices.DeleteFunc(gone, func(path string) bool { return byTurn[path] })
	absent, err := absentFromFolder(ctx, g, gone)
	if err != nil || len(absent) == 0 {
		return base, err
	}
	var paths bytes.Buffer
	for path := range absent {
		paths.WriteString(path + "\x00")
	}
	return treeWith(ctx, g, base, &paths, "update-index", "-z", "--force-remove", "--stdin")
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

// deletedPaths is each path in from that to lacks.
func deletedPaths(ctx context.Context, g turnGit, from, to string) ([]string, error) {
	entries, err := g.changes(ctx, from, to, "--diff-filter=D")
	return entryPaths(entries), err
}

// ignoredOf is each of the paths the working folder's ignore files match as the turn ends. A path in a folder git is kept out of is
// taken as not ignored, so git reads no file there.
// absentFromFolder is each of the paths the working folder does not hold for a reason other than deleting it: it ignores it, or a
// sparse checkout leaves it out.
func absentFromFolder(ctx context.Context, g turnGit, paths []string) (map[string]bool, error) {
	absent, err := ignoredOf(ctx, g, paths)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, path := range paths {
		if !absent[path] {
			wanted[path] = true
		}
	}
	sparse, err := skipWorktree(ctx, g, wanted)
	if err != nil {
		return nil, err
	}
	for path, skipped := range sparse {
		if skipped {
			absent = withKey(absent, path)
		}
	}
	return absent, nil
}

func withKey(set map[string]bool, key string) map[string]bool {
	if set == nil {
		set = map[string]bool{}
	}
	set[key] = true
	return set
}

// underRealFolders is the paths the scan read whose folders are real folders: git refuses a path through a link, and fails every
// path checked with it.
func underRealFolders(g turnGit, paths []string) ([]string, error) {
	root, err := os.OpenRoot(workingFolderOf(g.dir))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	real := map[string]bool{}
	return slices.DeleteFunc(slices.Clone(paths), func(file string) bool {
		folder := path.Dir(file)
		if _, known := real[folder]; !known {
			real[folder] = realFolders(root, folder)
		}
		return !g.readable(file) || !real[folder]
	}), nil
}

func ignoredOf(ctx context.Context, g turnGit, paths []string) (map[string]bool, error) {
	paths, err := underRealFolders(g, paths)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, nil
	}
	// check-ignore reads each path as a pathspec, where a leading colon is magic; "./" makes it a plain path, and git says it back so.
	input := "./" + strings.Join(paths, "\x00./") + "\x00"
	env := withVars(g.env, "GIT_WORK_TREE="+workingFolderOf(g.dir))
	// A path the runner's index holds is in the folder's tree, as a file the agent tracks is whatever its ignore rules say, so it is
	// not asked about.
	output, err := gitOut(ctx, env, strings.NewReader(input), "-C", g.dir.WorkingFolder(), "check-ignore", "-z", "--stdin")
	if exitedWith(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ignored := map[string]bool{}
	for _, path := range splitNul(output) {
		ignored[strings.TrimPrefix(path, "./")] = true
	}
	return ignored, nil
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
