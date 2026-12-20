package runner

import (
	"context"
	"sort"
	"strconv"
	"strings"
)

// mostOversized is how many files larger than the runner patches whole it names in a patch; the folder's total size cap holds the
// agent's own to far fewer.
const mostOversized = 10_000

// largeChanges is each file that differs between from and to and is larger than most on either side. The trees are listed with
// their sizes and only the large files kept, so a change to any number of paths costs no more memory than its large files.
func (g turnGit) largeChanges(ctx context.Context, from, to string, most int64) ([]rawEntry, error) {
	large := map[string]bool{}
	for _, tree := range []string{from, to} {
		err := g.eachTreeFile(ctx, tree, func(file treeFile) error {
			if file.size <= most {
				return nil
			}
			if len(large) >= mostOversized {
				return errTooManyEntries
			}
			large[file.path] = true
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(large) == 0 {
		return nil, nil
	}
	return g.sidesOf(ctx, from, to, large)
}

// sidesOf is, for each of paths that differs between from and to, its mode and object on each side, as diff-tree writes them.
func (g turnGit) sidesOf(ctx context.Context, from, to string, paths map[string]bool) ([]rawEntry, error) {
	var sides [2]map[string]treeFile
	for at, tree := range []string{from, to} {
		sides[at] = map[string]treeFile{}
		err := g.eachTreeFile(ctx, tree, func(file treeFile) error {
			if paths[file.path] {
				sides[at][file.path] = file
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var entries []rawEntry
	for name := range paths {
		was, now := sides[0][name], sides[1][name]
		if was.mode == now.mode && was.object == now.object {
			continue
		}
		entries = append(entries, rawEntry{path: name, mode: was.modeOr(now), object: was.objectOr(now),
			newMode: now.modeOr(was), newObject: now.objectOr(was)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	return entries, nil
}

// treeFile is one entry `git ls-tree -r -l` lists: a file's mode, object, size (-1 for a gitlink, which has none) and path.
type treeFile struct {
	mode, object, path string
	size               int64
}

// modeOr is the file's mode, or the all-zero mode git writes for a side that has no file, as other does.
func (f treeFile) modeOr(other treeFile) string {
	if f.mode == "" {
		return "000000"
	}
	return f.mode
}

// objectOr is the file's object, or the all-zero object, as long as other's, for a side that has no file.
func (f treeFile) objectOr(other treeFile) string {
	if f.object == "" {
		return strings.Repeat("0", len(other.object))
	}
	return f.object
}

// eachTreeFile calls take with each file of tree, as `git ls-tree -r -l -z` lists it: "mode type object size", a tab, and the
// path, ended by NUL.
func (g turnGit) eachTreeFile(ctx context.Context, tree string, take func(treeFile) error) error {
	listing := &nulSplitter{take: func(record string) error {
		meta, name, found := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) != 4 {
			return nil
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			size = -1
		}
		return take(treeFile{mode: fields[0], object: fields[2], path: name, size: size})
	}}
	return gitTo(ctx, listing, g.env, nil, "ls-tree", "-r", "-l", "-z", "--full-tree", tree)
}
