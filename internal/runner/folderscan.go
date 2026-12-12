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
	// unstageable is each .gitmodules that is a link, which git refuses to stage and so is left out.
	unstageable []string
}

var errUnreadableTop = errors.New("a file git reads at the top of the working folder is not a plain file")

// scanFolder reads the working folder's folders, never following a link and opening no file but a .git file naming a repository,
// so nothing the agent left there can hold it. It does not go into a nested repository, nor into a folder git could not read.
// indexed is each folder the runner's index holds files under: git goes into one of those whatever .git it holds, and so does the
// scan.
func scanFolder(ctx context.Context, folder string, indexed map[string]bool) (folderScan, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return folderScan{}, err
	}
	defer root.Close()
	scan := folderScanner{root: root, indexed: indexed}
	err = scan.into(ctx, ".")
	return scan.found, err
}

// folderScanner is one pass over the working folder: where it reads, what it knows of the runner's index, and what it found.
type folderScanner struct {
	root    *os.Root
	indexed map[string]bool
	found   folderScan
}

func (s *folderScanner) into(ctx context.Context, rel string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := fs.ReadDir(s.root.FS(), rel)
	if err != nil && rel == "." {
		return err
	}
	if err != nil {
		s.found.unreadable = append(s.found.unreadable, rel)
		return nil
	}
	s.noteUnstageable(rel, entries)
	folders, kept, err := s.sortFolder(rel, entries)
	if err != nil {
		return err
	}
	switch kept {
	case keptNested:
		s.found.nested = append(s.found.nested, rel)
		return nil
	case keptUnreadable:
		s.found.unreadable = append(s.found.unreadable, rel)
		return nil
	}
	for _, folder := range folders {
		if err := s.into(ctx, folder); err != nil {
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

// sortFolder says what a folder's entries make it, and the folders in it to scan when it is a plain one. The .git of a folder the
// index holds files under is passed over, as git passes it over.
func (s *folderScanner) sortFolder(rel string, entries []fs.DirEntry) ([]string, folderKind, error) {
	var folders []string
	for _, entry := range entries {
		switch kind := entryKind(s.root, rel, entry); {
		case kind == keptNested && s.nestedMayBe(rel):
			if kept := dotGitKind(s.root, rel); kept != plainFolder {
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

// noteUnstageable notes each .gitmodules in a folder that is a link, which git refuses to stage.
func (s *folderScanner) noteUnstageable(rel string, entries []fs.DirEntry) {
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), ".gitmodules") && entry.Type()&fs.ModeSymlink != 0 {
			s.found.unstageable = append(s.found.unstageable, path.Join(rel, entry.Name()))
		}
	}
}

// nestedMayBe says whether a folder holding a .git may be a repository git keeps out: it is not the working folder's top, nor one
// the index holds files under.
func (s *folderScanner) nestedMayBe(rel string) bool {
	return rel != "." && !s.indexed[rel]
}

// entryKind is what one entry may make its folder: a repository's own when it is the folder's .git, which git never stages; one git
// could not read when it is a file git reads that is neither a plain file nor a link. A file system that tells case apart may hold
// .GIT beside or instead of .git, and git takes that for a plain folder.
func entryKind(root *os.Root, rel string, entry fs.DirEntry) folderKind {
	switch {
	case entry.Name() == ".git", strings.EqualFold(entry.Name(), ".git") && sameEntry(root, rel, entry.Name(), ".git"):
		return keptNested
	case slicesContainsFold(gitReads, entry.Name()) && !entry.Type().IsRegular() && entry.Type()&fs.ModeSymlink == 0:
		return keptUnreadable
	}
	return plainFolder
}

// sameEntry says whether two names in a folder are one entry, as they are on a file system that ignores case.
func sameEntry(root *os.Root, rel, name, other string) bool {
	one, err := root.Lstat(filepath.Join(filepath.FromSlash(rel), name))
	if err != nil {
		return false
	}
	two, err := root.Lstat(filepath.Join(filepath.FromSlash(rel), other))
	return err == nil && os.SameFile(one, two)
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
	kept, err := folderIn(root, gitDir)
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

// safeInRepository says whether git may look at a file of a repository: it is not there, or it is a plain file or folder inside
// root, itself or at the end of links that stay inside.
func safeInRepository(root *os.Root, name string) bool {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		// A root follows a link only while it stays inside, so this refuses one that leads outside.
		info, err = root.Stat(name)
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
