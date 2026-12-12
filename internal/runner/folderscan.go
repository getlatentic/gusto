package runner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// gitReads are the files git opens in each folder of a working tree it stages, and waits on if one is a FIFO that never answers.
// Git opens them without following a link, so a link is safe; names are matched as a file system that ignores case would.
var gitReads = []string{".gitignore", ".gitattributes", ".gitmodules"}

// folderScan is what one pass over the working folder found before git is let into it: each folder holding a repository of its own,
// and each folder where a file git reads is not a plain file. Git is kept out of both. Paths are relative and slash-separated.
type folderScan struct {
	nested     []string
	unreadable []string
}

var errUnreadableTop = errors.New("a file git reads at the top of the working folder is not a plain file")

// scanFolder reads the working folder's folders, never following a link and opening no file but a .git file naming a repository,
// so nothing the agent left there can hold it. It does not go into a nested repository, nor into a folder git could not read.
func scanFolder(ctx context.Context, folder string) (folderScan, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return folderScan{}, err
	}
	defer root.Close()
	var found folderScan
	err = scanInto(ctx, root, ".", &found)
	return found, err
}

func scanInto(ctx context.Context, root *os.Root, rel string, found *folderScan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := fs.ReadDir(root.FS(), rel)
	if err != nil && rel == "." {
		return err
	}
	if err != nil {
		found.unreadable = append(found.unreadable, rel)
		return nil
	}
	folders, kept, err := sortFolder(root, rel, entries)
	if err != nil {
		return err
	}
	switch kept {
	case keptNested:
		found.nested = append(found.nested, rel)
		return nil
	case keptUnreadable:
		found.unreadable = append(found.unreadable, rel)
		return nil
	}
	for _, folder := range folders {
		if err := scanInto(ctx, root, folder, found); err != nil {
			return err
		}
	}
	return nil
}

type folderKind int

const (
	plainFolder folderKind = iota
	keptNested
	keptUnreadable
)

// sortFolder says what a folder's entries make it, and the folders in it to scan when it is a plain one.
func sortFolder(root *os.Root, rel string, entries []fs.DirEntry) ([]string, folderKind, error) {
	var folders []string
	for _, entry := range entries {
		switch kind := entryKind(entry); {
		case kind == keptNested && rel != ".":
			if kept := dotGitKind(root, rel); kept != plainFolder {
				return nil, kept, nil
			}
		case kind == keptUnreadable && rel == ".":
			return nil, plainFolder, errUnreadableTop
		case kind == keptUnreadable:
			return nil, keptUnreadable, nil
		case kind == plainFolder && entry.IsDir():
			folders = append(folders, path.Join(rel, entry.Name()))
		}
	}
	return folders, plainFolder, nil
}

// entryKind is what one entry may make its folder: a repository's own when it is .git, which git never stages, one git could not
// read when it is a file git reads that is neither a plain file nor a link.
func entryKind(entry fs.DirEntry) folderKind {
	switch {
	case strings.EqualFold(entry.Name(), ".git"):
		return keptNested
	case slicesContainsFold(gitReads, entry.Name()) && !entry.Type().IsRegular() && entry.Type()&fs.ModeSymlink == 0:
		return keptUnreadable
	}
	return plainFolder
}

func slicesContainsFold(names []string, name string) bool {
	for _, each := range names {
		if strings.EqualFold(each, name) {
			return true
		}
	}
	return false
}

// dotGitKind is what a folder's .git makes it: a nested repository the runner stages itself; one git is to be kept out of, as git
// would wait on it or follow it outside the working folder; or a plain folder whose .git git passes over.
func dotGitKind(root *os.Root, folder string) folderKind {
	if holdsRepositoryAt(root, folder) {
		return keptNested
	}
	gitDir, kind := gitDirNamed(root, folder)
	if kind != keptNested {
		return kind
	}
	return gitDirKind(root, gitDir)
}

// gitDirNamed is the folder a .git is or names, with keptNested to say there is one to look at; else what the .git makes its folder.
func gitDirNamed(root *os.Root, folder string) (string, folderKind) {
	gitDir := filepath.Join(filepath.FromSlash(folder), ".git")
	info, err := root.Lstat(gitDir)
	switch {
	case err != nil:
		return "", plainFolder
	case info.Mode()&fs.ModeSymlink != 0:
		return "", keptUnreadable
	case info.IsDir():
		return gitDir, keptNested
	case !info.Mode().IsRegular():
		return "", plainFolder
	}
	target, named := gitdirTarget(root, gitDir)
	switch {
	case !named:
		return "", plainFolder
	case target == "":
		return "", keptUnreadable
	}
	return target, keptNested
}

// gitDirKind is what a folder that may be a repository, and is not one the runner can stage, makes the folder holding it: one to
// keep git out of when anything git would read to tell is a link, leads outside, or is not a plain file; else a plain folder.
func gitDirKind(root *os.Root, gitDir string) folderKind {
	info, err := root.Lstat(gitDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return plainFolder
	case err != nil, info.Mode()&fs.ModeSymlink != 0:
		return keptUnreadable
	case !info.IsDir():
		return plainFolder
	}
	for _, name := range []string{"HEAD", "commondir", "objects", "refs"} {
		if !safeInRepository(root, filepath.Join(gitDir, name)) {
			return keptUnreadable
		}
	}
	if !safeCommonDir(root, gitDir) {
		return keptUnreadable
	}
	return plainFolder
}

// safeCommonDir says whether the folder a repository's commondir names, if it has one, is inside root with its objects and refs
// plain folders there.
func safeCommonDir(root *os.Root, gitDir string) bool {
	if _, err := root.Lstat(filepath.Join(gitDir, "commondir")); err != nil {
		return true
	}
	kept, err := root.OpenRoot(gitDir)
	if err != nil {
		return false
	}
	defer kept.Close()
	common := commonDir(root, agentRepo{root: kept}, gitDir)
	if common == "" {
		return false
	}
	for _, name := range []string{"", "objects", "refs"} {
		if !safeInRepository(root, filepath.Join(common, name)) {
			return false
		}
	}
	return true
}

// safeInRepository says whether git may look at a file of a repository: it is not there, or it is a plain file or folder, not a
// link, inside root.
func safeInRepository(root *os.Root, name string) bool {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	return err == nil && (info.Mode().IsRegular() || info.IsDir())
}

// holdsRepositoryAt says whether a folder holds a repository git would stage as one, and not a .git it would pass over.
func holdsRepositoryAt(root *os.Root, folder string) bool {
	repo, ok := repositoryIn(root, folder)
	if ok {
		repo.close()
	}
	return ok
}
