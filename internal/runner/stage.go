package runner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// stageFolder stages the working folder but the nested repositories and what the scan leaves out, then the ignore files that hide
// themselves, and the files the agent tracks that its ignore rules match. Those last two do not fail the snapshot: what cannot be
// read or staged is logged and left out.
func stageFolder(ctx context.Context, dir task.Dir, env []string, hashLen int, nested []string, scan *folderScan) error {
	if err := dropCaseRenamed(ctx, dir, env); err != nil {
		if err := loggedUnlessStopped(ctx, dir, "files renamed by case only keep their old names", err); err != nil {
			return err
		}
	}
	if err := addFolder(ctx, dir, env, nested, scan); err != nil {
		return err
	}
	if err := revealHiddenRules(ctx, dir, env, scan.ignoreFiles); err != nil {
		if err := loggedUnlessStopped(ctx, dir, "ignore files that hide themselves are left out", err); err != nil {
			return err
		}
	}
	paths, err := trackedPaths(ctx, dir, hashLen, leftOut(nested, scan.unreadable, scan.unstageable))
	if err != nil {
		return loggedUnlessStopped(ctx, dir, "the agent's index could not be read to stage what it tracks", err)
	}
	if err := addTrackedIgnored(ctx, dir, env, paths); err != nil {
		return loggedUnlessStopped(ctx, dir, "files the agent tracks that its ignore rules match are left out", err)
	}
	return nil
}

// loggedUnlessStopped logs what failed and goes on, unless the deadline passed.
func loggedUnlessStopped(ctx context.Context, dir task.Dir, what string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slog.Warn(what, "task", dir.Path(), "err", err)
	return nil
}

// addFolder stages the working folder but the nested repositories and the paths the scan left out. A file the runner may not open
// is left out too, and the scan notes it, so the turn still has a record. An attribute can make git refuse a file, as a
// working-tree-encoding the file is not written in does; then the folder is staged again with no file re-encoded, and logged.
func addFolder(ctx context.Context, dir task.Dir, env []string, nested []string, scan *folderScan) error {
	if err := writeAttributes(dir, "* -ident\n"); err != nil {
		return err
	}
	err := addAllBut(ctx, dir, env, nested, scan.unreadable, scan.unstageable)
	for try := 0; err != nil && ctx.Err() == nil && try < mostAddTries; try++ {
		unopened := unopenedFiles(err)
		if len(unopened) == 0 {
			break
		}
		slog.Warn("files the runner may not open are left out of the snapshot", "task", dir.Path(), "files", len(unopened),
			"first", unopened[0])
		scan.unstageable = append(scan.unstageable, unopened...)
		err = addAllBut(ctx, dir, env, nested, scan.unreadable, scan.unstageable)
	}
	if err == nil || ctx.Err() != nil {
		return err
	}
	slog.Warn("git refused a file of the folder; it is staged again with no file re-encoded", "task", dir.Path(), "err", err)
	if err := writeAttributes(dir, "* -ident -working-tree-encoding\n"); err != nil {
		return err
	}
	return addAllBut(ctx, dir, env, nested, scan.unreadable, scan.unstageable)
}

// writeAttributes sets the attributes of the runner's own repository, which outrank the folder's .gitattributes. Staging keeps
// every file as the agent wrote it: ident would fold "$Id: text $" to "$Id$".
func writeAttributes(dir task.Dir, content string) error {
	attributes := filepath.Join(objectsOf(dir), "info", "attributes")
	if err := os.MkdirAll(filepath.Dir(attributes), 0o700); err != nil {
		return err
	}
	return os.WriteFile(attributes, []byte(content), 0o600)
}

// mostAddTries is how many times staging is tried again with the files git could not open left out: git names only as many as
// its error output holds.
const mostAddTries = 8

// unopenedFile matches git's line for a file of the folder it could not open.
var unopenedFile = regexp.MustCompile(`error: open\("(.+?)"\): `)

// unopenedFiles is each file git says it could not open in a failed git add.
func unopenedFiles(err error) []string {
	var files []string
	for _, match := range unopenedFile.FindAllStringSubmatch(err.Error(), -1) {
		files = append(files, match[1])
	}
	return files
}

// mostTrackedBytes is how much of the agent's tracked paths the runner holds to find those its ignore rules match.
const mostTrackedBytes = 64 << 20

// addTrackedIgnored stages each of the paths the agent's index tracks that the folder's ignore rules match, as a file committed
// with `git add -f`: git add -A leaves out what is ignored, though the agent's git records changes to it.
func addTrackedIgnored(ctx context.Context, dir task.Dir, env []string, tracked []string) error {
	if len(tracked) == 0 {
		return nil
	}
	ignored, err := ignoredPaths(ctx, dir, env, tracked)
	if err != nil || len(ignored) == 0 {
		return err
	}
	return addForced(ctx, dir, env, ignored)
}

// trackedPaths is each file the agent's index tracks that git could stage: in the folder's own .git, not a nested repository or a
// folder kept as one entry or a file a sparse checkout leaves out, and under real folders that are not left out. At most
// mostTrackedBytes of them are held.
func trackedPaths(ctx context.Context, dir task.Dir, hashLen int, left map[string]bool) ([]string, error) {
	root, err := os.OpenRoot(workingFolderOf(dir))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	check := stageCheck{root: root, left: left, real: map[string]bool{}}
	var paths []string
	held := 0
	err = eachAgentEntry(ctx, dir, hashLen, func(entry indexEntry) error {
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

// mostTrackedEntries is the most entries of the agent's index the runner reads to stage what it tracks as the agent's git does.
const mostTrackedEntries = 1 << 22

// eachAgentEntry gives take each entry of the agent's index, as eachEntry reads it. An index the runner cannot open has none.
func eachAgentEntry(ctx context.Context, dir task.Dir, hashLen int, take func(indexEntry) error) error {
	repo, ok := openAgentRepo(workingFolderOf(dir))
	if !ok {
		return nil
	}
	defer repo.close()
	file, err := repo.root.openPlain("index")
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > mostAgentIndex {
		return errBadIndex
	}
	index := indexReader{lines: bufio.NewReaderSize(file, mostRecord+16), hashLen: hashLen, openShared: repo.root.openPlain}
	return index.eachEntry(ctx, mostTrackedEntries, take)
}

// stageCheck says whether git can stage a path the agent's index names.
type stageCheck struct {
	root *os.Root
	left map[string]bool
	real map[string]bool
}

// wants says whether an entry is a file in the folder that git can stage.
func (c stageCheck) wants(entry indexEntry) bool {
	return !entry.folder && !entry.skips && !entry.gitlink && bytes.Count(entry.name, []byte("/")) <= mostFolderDepth && c.allows(string(entry.name))
}

func (c stageCheck) allows(file string) bool {
	if file == "" || pathpkg.Clean(file) != file || !filepath.IsLocal(file) {
		return false
	}
	if strings.Count(file, "/") > mostFolderDepth {
		return false
	}
	folder, base := splitLast(file)
	return !c.left[file] && !strings.EqualFold(base, ".git") && c.folderAllowed(folder)
}

// folderAllowed says whether a folder is a real folder, not a link, that is not left out and not git's own, with each folder on its
// way the same. Each folder is looked at once, from the one it is in, so a path of many folders costs a look at each, not at each of
// the folders before it.
func (c stageCheck) folderAllowed(folder string) bool {
	if folder == "." {
		return true
	}
	if known, found := c.real[folder]; found {
		return known
	}
	parent, base := splitLast(folder)
	if !c.folderAllowed(parent) {
		// Not kept: what lies below a folder that is not allowed is not looked at, and the map holds only the folders that were.
		return false
	}
	allowed := !c.left[folder] && !strings.EqualFold(base, ".git")
	if allowed {
		info, err := c.root.Lstat(filepath.FromSlash(folder))
		allowed = err == nil && info.IsDir()
	}
	c.real[folder] = allowed
	return allowed
}

// splitLast is the folder a slash-separated path is in, "." for the top, and its last name.
func splitLast(file string) (string, string) {
	at := strings.LastIndexByte(file, '/')
	if at < 0 {
		return ".", file
	}
	return file[:at], file[at+1:]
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
	stat := folderStat{root: root}
	defer stat.close()
	for _, each := range splitNul(output) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		each = strings.TrimPrefix(each, "./")
		if info, err := stat.lstat(each); err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
			ignored = append(ignored, each)
		}
	}
	return ignored, nil
}

// folderStat looks at files of a folder through a root opened at the folder they are in, kept while the files that follow are in it
// too, so that a file costs a look at its name and not at each folder on its way.
type folderStat struct {
	root   *os.Root
	folder string
	sub    *os.Root
}

func (f *folderStat) lstat(file string) (fs.FileInfo, error) {
	folder, base := splitLast(file)
	if folder == "." {
		return f.root.Lstat(base)
	}
	if f.sub == nil || f.folder != folder {
		f.close()
		sub, err := f.root.OpenRoot(filepath.FromSlash(folder))
		if err != nil {
			return nil, err
		}
		f.sub, f.folder = sub, folder
	}
	return f.sub.Lstat(base)
}

func (f *folderStat) close() {
	if f.sub != nil {
		f.sub.Close()
		f.sub = nil
	}
}

// addForced stages the paths, each read literally, whatever the ignore rules say.
func addForced(ctx context.Context, dir task.Dir, env []string, paths []string) error {
	refused := 0
	return addForcedIn(ctx, dir, env, paths, &refused)
}

// mostRefused is how many files git may refuse to stage, each found by halving the paths a refused call was given, before the rest
// are given up on.
const mostRefused = 64

// addForcedIn stages the paths in one call. When git refuses the call, the paths are halved and each half staged on its own, so one
// file git cannot stage, as an attribute the agent wrote can make one, does not keep the others out; a single path git refuses is left
// out, logged by the caller's count.
func addForcedIn(ctx context.Context, dir task.Dir, env []string, paths []string, refused *int) error {
	// update-index takes each path as it is and records it as add does, where add -f matches every pathspec against every entry.
	input := strings.Join(paths, "\x00") + "\x00"
	_, err := gitOut(ctx, env, strings.NewReader(input), "-C", dir.WorkingFolder(), "update-index", "--add", "-z", "--stdin")
	if err == nil || ctx.Err() != nil {
		return err
	}
	if len(paths) == 1 {
		if *refused++; *refused > mostRefused {
			return err
		}
		slog.Warn("a tracked file that the ignore rules match cannot be staged, so it is left out", "task", dir.Path(), "path", paths[0], "err", err)
		return nil
	}
	half := len(paths) / 2
	if err := addForcedIn(ctx, dir, env, paths[:half], refused); err != nil {
		return err
	}
	return addForcedIn(ctx, dir, env, paths[half:], refused)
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
