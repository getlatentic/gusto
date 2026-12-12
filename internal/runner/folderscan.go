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

// dotGitKind is what a folder's .git makes it: a nested repository, one git would wait on to tell whether it is a repository (its
// HEAD neither a plain file nor a link, or a .git file naming a folder outside), or a plain folder whose .git git passes over.
func dotGitKind(root *os.Root, folder string) folderKind {
	if holdsRepositoryAt(root, folder) {
		return keptNested
	}
	gitDir := filepath.Join(filepath.FromSlash(folder), ".git")
	info, err := root.Lstat(gitDir)
	if err == nil && info.Mode().IsRegular() {
		target, named := gitdirTarget(root, gitDir)
		switch {
		case named && target == "":
			return keptUnreadable
		case !named:
			return plainFolder
		}
		gitDir = target
	}
	head, err := root.Lstat(filepath.Join(gitDir, "HEAD"))
	if err == nil && !head.Mode().IsRegular() && head.Mode()&fs.ModeSymlink == 0 {
		return keptUnreadable
	}
	return plainFolder
}

// holdsRepositoryAt says whether a folder holds a repository git would stage as one, and not a .git it would pass over.
func holdsRepositoryAt(root *os.Root, folder string) bool {
	repo, ok := repositoryIn(root, folder)
	if ok {
		repo.close()
	}
	return ok
}
