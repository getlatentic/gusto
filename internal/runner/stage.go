package runner

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// stageFolder stages the working folder but the nested repositories and what the scan leaves out, and the files the agent tracks
// that its ignore rules match.
func stageFolder(ctx context.Context, dir task.Dir, env []string, head string, nested []string, scan folderScan) error {
	if err := addFolder(ctx, dir, env, nested, scan.unreadable, scan.unstageable); err != nil {
		return err
	}
	return addTrackedIgnored(ctx, dir, env, head, leftOut(nested, scan.unreadable, scan.unstageable))
}

// addFolder stages the working folder but the paths left out. An attribute can make git refuse a file, as a working-tree-encoding
// the file is not written in does; then the folder is staged again with no file re-encoded, and logged, so the turn still has a
// record.
func addFolder(ctx context.Context, dir task.Dir, env []string, left ...[]string) error {
	err := addAllBut(ctx, dir, env, left...)
	if err == nil || ctx.Err() != nil {
		return err
	}
	slog.Warn("git refused a file of the folder; it is staged again with no file re-encoded", "task", dir.Path(), "err", err)
	attributes := filepath.Join(objectsOf(dir), "info", "attributes")
	if err := os.MkdirAll(filepath.Dir(attributes), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(attributes, []byte("* -working-tree-encoding\n"), 0o600); err != nil {
		return err
	}
	return addAllBut(ctx, dir, env, left...)
}

// mostTrackedBytes is how much of the agent's tracked paths the runner holds to find those its ignore rules match.
const mostTrackedBytes = 64 << 20

// addTrackedIgnored stages each file the agent's index tracks that the folder's ignore rules match, as a file committed with
// `git add -f`: git add -A leaves out what is ignored, though the agent's git records changes to it. left is each path, and what
// is under it, that the snapshot leaves out. Nothing here fails the snapshot: what cannot be read or staged is logged and left out.
func addTrackedIgnored(ctx context.Context, dir task.Dir, env []string, head string, left map[string]bool) error {
	// A repository with no commit yet is in the hash the runner's repository is made in when there is no head.
	hashLen := objectLen(head) / 2
	paths, err := trackedPaths(ctx, dir, hashLen, left)
	if err == nil && len(paths) > 0 {
		paths, err = ignoredPaths(ctx, dir, env, paths)
	}
	if err == nil && len(paths) > 0 {
		err = addForced(ctx, dir, env, paths)
	}
	if err != nil && ctx.Err() == nil {
		slog.Warn("files the agent tracks that its ignore rules match are left out of the snapshot", "task", dir.Path(), "err", err)
		return nil
	}
	return ctx.Err()
}

// trackedPaths is each file the agent's index tracks that git could stage: in the folder's own .git, not a nested repository or a
// folder kept as one entry or a file a sparse checkout leaves out, and under real folders that are not left out.
func trackedPaths(ctx context.Context, dir task.Dir, hashLen int, left map[string]bool) ([]string, error) {
	repo, ok := openAgentRepo(workingFolderOf(dir))
	if !ok {
		return nil, nil
	}
	defer repo.close()
	file, err := repo.root.OpenFile("index", os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, nil
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > mostAgentIndex {
		return nil, errBadIndex
	}
	root, err := os.OpenRoot(workingFolderOf(dir))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	index := indexReader{lines: bufio.NewReaderSize(file, mostRecord+16), hashLen: hashLen, openShared: repo.root.openPlain}
	return index.stageable(ctx, stageCheck{root: root, left: left, real: map[string]bool{}})
}

// stageCheck says whether git can stage a path the agent's index names.
type stageCheck struct {
	root *os.Root
	left map[string]bool
	real map[string]bool
}

// wants says whether an entry is a file in the folder that git can stage.
func (c stageCheck) wants(entry indexEntry) bool {
	return !entry.folder && !entry.skips && !entry.gitlink && c.allows(string(entry.name))
}

func (c stageCheck) allows(file string) bool {
	if file == "" || pathpkg.Clean(file) != file || !filepath.IsLocal(file) {
		return false
	}
	for at := file; at != "."; at = pathpkg.Dir(at) {
		if c.left[at] || strings.EqualFold(pathpkg.Base(at), ".git") {
			return false
		}
	}
	folder := pathpkg.Dir(file)
	if _, known := c.real[folder]; !known {
		c.real[folder] = realFolders(c.root, folder)
	}
	return c.real[folder]
}

// mostTrackedEntries is the most entries of the agent's index the runner reads to find the files its ignore rules match.
const mostTrackedEntries = 1 << 22

// stageable reads every entry of the index and keeps the paths of files the check allows, at most mostTrackedBytes of them.
func (r *indexReader) stageable(ctx context.Context, check stageCheck) ([]string, error) {
	var paths []string
	held := 0
	err := r.eachEntry(ctx, mostTrackedEntries, func(entry indexEntry) error {
		if !check.wants(entry) {
			return nil
		}
		if held += len(entry.name); held > mostTrackedBytes {
			return errors.New("the agent's index tracks more paths than the runner holds")
		}
		paths = append(paths, string(entry.name))
		return nil
	})
	return paths, err
}

// ignoredPaths is each of the paths the folder's ignore rules match that the runner's index does not hold, and that is in the folder.
func ignoredPaths(ctx context.Context, dir task.Dir, env []string, paths []string) ([]string, error) {
	input := "./" + strings.Join(paths, "\x00./") + "\x00"
	output, err := gitOut(ctx, env, strings.NewReader(input), "-C", dir.WorkingFolder(), "check-ignore", "-z", "--stdin")
	if exitedWith(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(workingFolderOf(dir))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var ignored []string
	for _, each := range splitNul(output) {
		each = strings.TrimPrefix(each, "./")
		if info, err := root.Lstat(filepath.FromSlash(each)); err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
			ignored = append(ignored, each)
		}
	}
	return ignored, nil
}

// addForced stages the paths, each read literally, whatever the ignore rules say.
func addForced(ctx context.Context, dir task.Dir, env []string, paths []string) error {
	input := ":(literal)" + strings.Join(paths, "\x00:(literal)") + "\x00"
	_, err := gitOut(ctx, env, strings.NewReader(input), "-C", dir.WorkingFolder(), "add", "-f", "--pathspec-from-file=-",
		"--pathspec-file-nul")
	return err
}

// leftOut is the set of the paths the snapshot leaves out.
func leftOut(lists ...[]string) map[string]bool {
	left := map[string]bool{}
	for _, list := range lists {
		for _, each := range list {
			left[each] = true
		}
	}
	return left
}
