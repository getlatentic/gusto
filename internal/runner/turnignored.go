package runner

import (
	"bytes"
	"context"
	"os"
	"path"
	"slices"
	"strings"
)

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

// deletedPaths is each path in from that to lacks.
func deletedPaths(ctx context.Context, g turnGit, from, to string) ([]string, error) {
	entries, err := g.changes(ctx, from, to, "--diff-filter=D")
	return entryPaths(entries), err
}

// absentFromFolder is each of the paths the working folder does not hold for a reason other than deleting it: it ignores it while
// the agent's index still tracks it, or a sparse checkout leaves it out. An ignored path the agent's index no longer tracks was
// removed from it, as git rm does, which is the turn's.
func absentFromFolder(ctx context.Context, g turnGit, paths []string) (map[string]bool, error) {
	ignored, err := ignoredOf(ctx, g, paths)
	if err != nil {
		return nil, err
	}
	absent, err := agentTracks(ctx, g, ignored)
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

// ignoredOf is each of the paths the working folder's ignore files match as the turn ends. A path in a folder git is kept out of is
// taken as not ignored, so git reads no file there.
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
