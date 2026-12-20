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
	// unstageable is each path git would refuse to stage, fail on, or take longer to stage than the runner waits, and so is left
	// out: a .gitmodules that is a link, a name git takes for .git, a path longer than the system lets one be, a file too large, a
	// FIFO, socket or device.
	unstageable []string
	// ignoreFiles is the file git reads as .gitignore in each folder scanned, whatever case it is written in.
	ignoreFiles []string
}

// unreadableTop is a file git reads at the top of the working folder that it would wait on or read whole: not a plain file, or too
// large. Git reads it whatever it is told to leave out, so nothing of the folder can be staged.
type unreadableTop struct{ name string }

func (u unreadableTop) Error() string {
	return u.name + ", which git reads at the top of the working folder, is not a plain file or is too large"
}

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
	scan := folderScanner{root: root, indexed: indexed, folderLen: len(folder), left: map[string]bool{}}
	err = scan.into(ctx, ".")
	scan.found.unstageable = append(scan.found.unstageable, scan.sizes.overTotal()...)
	return scan.found, err
}

// folderScanner is one pass over the working folder: where it reads, what it knows of the runner's index, how long the folder's
// own path is, the sizes of the files it found, what it left out, and what it found.
type folderScanner struct {
	root      *os.Root
	indexed   map[string]bool
	folderLen int
	sizes     fileSizes
	left      map[string]bool
	found     folderScan
}

// mostFolderDepth is how many folders deep the runner looks into the working folder; one below it is left out and named as unreadable.
const mostFolderDepth = 64

// stops says whether the scan does not go into a folder, and why when it is an error: the deadline has passed, or the folder is past
// the depth the runner reads and is noted as unreadable. Such a folder is not a project's, and reading each folder through the root
// costs the folders above it, so the cost of a chain grows with the square of its depth.
func (s *folderScanner) stops(ctx context.Context, rel string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return true, err
	}
	if strings.Count(rel, "/") < mostFolderDepth {
		return false, nil
	}
	s.found.unreadable = append(s.found.unreadable, rel)
	return true, nil
}

func (s *folderScanner) into(ctx context.Context, rel string) error {
	if stop, err := s.stops(ctx, rel); stop {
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
	folders, kept, err := s.sortEntries(rel, entries)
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

// sortEntries notes what in a folder git cannot stage, and says what its entries make it, with the folders in it to scan.
func (s *folderScanner) sortEntries(rel string, entries []fs.DirEntry) ([]string, folderKind, error) {
	noted, notedOut := len(s.found.ignoreFiles), len(s.found.unstageable)
	s.noteUnstageable(rel, entries)
	folders, kept, err := s.sortFolder(rel, entries)
	if kept != plainFolder {
		// Git is kept out of the folder, so nothing asks it about the folder's own files.
		s.found.ignoreFiles = s.found.ignoreFiles[:noted]
		for _, name := range s.found.unstageable[notedOut:] {
			delete(s.left, name)
		}
		s.found.unstageable = s.found.unstageable[:notedOut]
	}
	return folders, kept, err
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
			return nil, plainFolder, unreadableTop{entry.Name()}
		case kind == keptUnreadable:
			return nil, keptUnreadable, nil
		case kind == plainFolder && s.toScan(rel, entry):
			folders = append(folders, path.Join(rel, entry.Name()))
		}
	}
	return folders, plainFolder, nil
}

// noteUnstageable notes each entry of a folder git cannot stage: a .gitmodules that is a link, a name git takes for .git, a path
// longer than the system lets git open, a file larger than the runner stages. It counts the size of each other file, and notes
// each .gitignore.
func (s *folderScanner) noteUnstageable(rel string, entries []fs.DirEntry) {
	for _, entry := range entries {
		name := path.Join(rel, entry.Name())
		link := entry.Type()&fs.ModeSymlink != 0
		switch {
		case strings.EqualFold(entry.Name(), ".gitmodules") && link, takenForDotGit(entry.Name(), link),
			s.folderLen+1+len(name) >= mostPathLen(), unstageableKind(entry.Type()):
			s.leaveOut(name)
		case entry.Type().IsRegular():
			if info, err := entry.Info(); err == nil && !s.sizes.add(name, info.Size()) {
				s.leaveOut(name)
			} else if s.readAsIgnoreFile(rel, entry) {
				s.found.ignoreFiles = append(s.found.ignoreFiles, name)
			}
		}
	}
}

// readAsIgnoreFile says whether entry is the file git reads as rel's .gitignore: named so, or, on a file system that ignores case,
// the same file under another case.
func (s *folderScanner) readAsIgnoreFile(rel string, entry fs.DirEntry) bool {
	if entry.Name() == ".gitignore" {
		return true
	}
	if !strings.EqualFold(entry.Name(), ".gitignore") {
		return false
	}
	opened, err := s.root.Lstat(path.Join(rel, ".gitignore"))
	if err != nil {
		return false
	}
	found, err := entry.Info()
	return err == nil && os.SameFile(opened, found)
}

// unstageableKind is a FIFO, socket or device: git skips one it does not track, and fails on one where a file it tracks was.
func unstageableKind(kind fs.FileMode) bool {
	return kind&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice|fs.ModeCharDevice|fs.ModeIrregular) != 0
}

func (s *folderScanner) leaveOut(name string) {
	s.left[name] = true
	s.found.unstageable = append(s.found.unstageable, name)
}

// toScan says whether an entry is a folder to scan: one noteUnstageable did not leave out.
func (s *folderScanner) toScan(rel string, entry fs.DirEntry) bool {
	return entry.IsDir() && !s.left[path.Join(rel, entry.Name())]
}

// nestedMayBe says whether a folder holding a .git may be a repository git keeps out: it is not the working folder's top, nor one
// the index holds files under.
func (s *folderScanner) nestedMayBe(rel string) bool {
	return rel != "." && !s.indexed[rel]
}

// entryKind is what one entry may make its folder: a repository's own when it is the folder's .git, which git never stages; one git
// could not read when it is a file git reads that is neither a plain file nor a link, or one git would read whole that is larger than
// any such file is. A file system that tells case apart may hold
// .GIT beside or instead of .git, and git takes that for a plain folder.
func entryKind(root *os.Root, rel string, entry fs.DirEntry) folderKind {
	switch {
	case entry.Name() == ".git", strings.EqualFold(entry.Name(), ".git") && sameEntry(root, rel, entry.Name(), ".git"):
		return keptNested
	case slicesContainsFold(gitReads, entry.Name()) && !entry.Type().IsRegular() && entry.Type()&fs.ModeSymlink == 0:
		return keptUnreadable
	case slicesContainsFold(gitReads, entry.Name()) && entry.Type().IsRegular() && tooLargeToRead(entry, rel == "."):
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

// holdsRepositoryAt says, of a folder the scan went down into, whether it holds a repository git would stage as one, and not a .git it would pass over.
func holdsRepositoryAt(root *os.Root, folder string) bool {
	repo, ok := repositoryAt(root, folder)
	if ok {
		repo.close()
	}
	return ok
}
