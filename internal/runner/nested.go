package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// The runner stages the repositories nested in the working folder itself. Git, staging one, opens it and reads its configuration
// and refs, which are the agent's, and newer git reads configuration that can name a FIFO that never answers. So every nested
// repository is kept out of `git add`, and its gitlink is the commit its HEAD names, read as the runner reads the agent's own refs.

// mostGitdirFile is the largest .git file, naming where a nested repository is kept, the runner reads.
const mostGitdirFile = 4 << 10

// nestedRepos is each repository nested in the working folder now that git would stage: one the scan found where the folder does
// not ignore it, or one staged at the start, read from the runner's index. Each gitlink staged at the start whose path is not a
// folder holding a repository now, being deleted, made a plain folder, or replaced by a link, is taken out of the index first, as
// git asks no question about a path inside one.
func nestedRepos(ctx context.Context, dir task.Dir, env []string, scan folderScan, staged map[string]bool) ([]string, error) {
	nested, gone := stillNested(dir, scan, staged)
	if err := unstage(ctx, dir, env, gone); err != nil {
		return nil, err
	}
	ignored, err := ignoredOf(ctx, turnGit{dir: dir, env: env}, scan.nested)
	if err != nil {
		return nil, err
	}
	for _, path := range scan.nested {
		if staged[path] || !ignored[path] {
			nested = append(nested, path)
		}
	}
	return nested, nil
}

// stillNested sorts the gitlinks staged at the start the scan did not find: each that is a folder holding a repository now, and
// each gone.
func stillNested(dir task.Dir, scan folderScan, staged map[string]bool) (nested, gone []string) {
	found := map[string]bool{}
	for _, path := range scan.nested {
		found[path] = true
	}
	for path := range staged {
		switch {
		case found[path]:
		case holdsRepository(dir, path):
			nested = append(nested, path)
		default:
			gone = append(gone, path)
		}
	}
	return nested, gone
}

// stagedIndex is what the runner's index holds as last staged: the path of each gitlink, a nested repository, and each folder any
// entry is under.
type stagedIndex struct {
	gitlinks, folders map[string]bool
}

func readStaged(ctx context.Context, dir task.Dir, env []string) (stagedIndex, error) {
	staged := stagedIndex{gitlinks: map[string]bool{}, folders: map[string]bool{}}
	records := &nulSplitter{take: func(record string) error {
		meta, path, ok := strings.Cut(record, "\t")
		if !ok {
			return nil
		}
		if strings.HasPrefix(meta, "160000 ") {
			staged.gitlinks[path] = true
		}
		for folder := pathpkg.Dir(path); folder != "." && !staged.folders[folder]; folder = pathpkg.Dir(folder) {
			staged.folders[folder] = true
		}
		return nil
	}}
	err := gitTo(ctx, records, env, nil, "-C", dir.WorkingFolder(), "ls-files", "-z", "--stage")
	return staged, err
}

// holdsRepository says whether path is a folder, not a link, holding a repository git would stage as one.
func holdsRepository(dir task.Dir, path string) bool {
	root, err := os.OpenRoot(workingFolderOf(dir))
	if err != nil {
		return false
	}
	defer root.Close()
	repo, ok := repositoryIn(root, path)
	if ok {
		repo.close()
	}
	return ok
}

// unstage takes gitlinks out of the runner's index, so `git add` takes what is in their folders now, if anything, as plain files.
func unstage(ctx context.Context, dir task.Dir, env []string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	input := strings.Join(paths, "\x00") + "\x00"
	_, err := gitOut(ctx, env, strings.NewReader(input), "-C", dir.WorkingFolder(), "update-index", "-z", "--force-remove", "--stdin")
	return err
}

// addAllBut stages the working folder, the paths left out, the pathspecs read from stdin so there may be any number.
func addAllBut(ctx context.Context, dir task.Dir, env []string, left ...[]string) error {
	var pathspecs strings.Builder
	pathspecs.WriteString(".\x00")
	for _, paths := range left {
		for _, path := range paths {
			pathspecs.WriteString(":(exclude,literal)" + path + "\x00")
		}
	}
	_, err := gitOut(ctx, env, strings.NewReader(pathspecs.String()), "-C", dir.WorkingFolder(), "add", "-A",
		"--pathspec-from-file=-", "--pathspec-file-nul")
	// Git stages everything else and still says so when a path left out is one the ignore rules match: nothing was refused.
	if exitedWith(err, 1) && strings.Contains(err.Error(), "ignored by one of your .gitignore files") {
		return nil
	}
	return err
}

// mostNestedPackedBytes is how many bytes of packed-refs files are read across all of a working folder's nested repositories; a
// nested repository past it is left as it was, as one whose HEAD cannot be read is.
const mostNestedPackedBytes = 32 << 20

// stageNested writes each nested repository's gitlink into the runner's index: the commit its HEAD names. One whose HEAD names no
// commit the runner can read, or names it in another hash than the runner's repository uses, is left as it was staged before, or
// out when it was not, and logged.
func stageNested(ctx context.Context, dir task.Dir, env []string, nested []string, objectLen int) error {
	if len(nested) == 0 {
		return nil
	}
	root, err := os.OpenRoot(workingFolderOf(dir))
	if err != nil {
		return err
	}
	defer root.Close()
	var info bytes.Buffer
	packedBudget := int64(mostNestedPackedBytes)
	chain := newRealChain(root)
	for _, path := range nested {
		if err := ctx.Err(); err != nil {
			return err
		}
		head := nestedHead(ctx, root, path, &packedBudget, chain)
		if len(head) != objectLen {
			slog.Warn("a nested repository's commit cannot be read, so it is left as it was", "task", dir.Path(), "path", path)
			head = ""
		}
		if head == "" {
			continue
		}
		fmt.Fprintf(&info, "160000 %s\t%s\x00", head, path)
	}
	_, err = gitOut(ctx, env, &info, "-C", dir.WorkingFolder(), "update-index", "-z", "--index-info")
	return err
}

// nestedHead is the commit a nested repository's HEAD names, read through root, so neither its .git nor the file naming where it is
// kept can lead outside the working folder.
func nestedHead(ctx context.Context, root *os.Root, path string, packedBudget *int64, chain *realChain) string {
	if !chain.folders(path) {
		return ""
	}
	repo, ok := repositoryAt(root, path)
	if !ok {
		return ""
	}
	defer repo.close()
	repo.packedBudget = packedBudget
	return repo.head(ctx)
}

// repositoryIn is the repository a folder of the working folder holds, as git tells one: a .git folder, or a .git file naming one,
// with a HEAD that is a plain file and objects and refs folders, its own or, for a linked worktree, those its commondir names. Each
// is inside root. It is to be closed.
func repositoryIn(root *os.Root, folder string) (agentRepo, bool) {
	if !realFolders(root, folder) {
		return agentRepo{}, false
	}
	return repositoryAt(root, folder)
}

// repositoryAt is repositoryIn for a folder already known to be reached through real folders, as one the scan came to by going down
// into them is.
func repositoryAt(root *os.Root, folder string) (agentRepo, bool) {
	gitDir, ok := gitDirOf(root, folder)
	if !ok {
		return agentRepo{}, false
	}
	kept, err := folderIn(root, gitDir)
	if err != nil {
		return agentRepo{}, false
	}
	repo := agentRepo{gitDir: filepath.Join(root.Name(), gitDir), root: kept, tables: &tableMemo{}, commonTables: &tableMemo{}}
	if _, err := kept.Lstat("commondir"); err == nil {
		common := commonDir(root, repo, gitDir)
		shared, err := folderIn(root, common)
		if common == "" || err != nil {
			repo.close()
			return agentRepo{}, false
		}
		repo.common = &shared
	}
	if !looksLikeRepository(repo) {
		repo.close()
		return agentRepo{}, false
	}
	return repo, true
}

// gitDirOf is the folder's .git when it is a folder, or where it says the repository is when it is a file naming a place inside root.
func gitDirOf(root *os.Root, folder string) (string, bool) {
	gitDir := filepath.Join(filepath.FromSlash(folder), ".git")
	info, err := root.Lstat(gitDir)
	switch {
	case err != nil:
		return "", false
	case info.Mode().IsRegular():
		gitDir, _ = gitdirTarget(root, gitDir)
		return gitDir, gitDir != ""
	}
	return gitDir, info.IsDir()
}

// realFolders says whether a slash-separated path and each folder above it inside root is a folder, not a link: a root follows links
// inside it, and git refuses a path through one.
func realFolders(root *os.Root, folder string) bool {
	return newRealChain(root).folders(folder)
}

// realChain remembers which folders it has found real, so that folders that share the folders above them look at each of those once.
type realChain struct {
	root  *os.Root
	known map[string]bool
}

func newRealChain(root *os.Root) *realChain {
	return &realChain{root: root, known: map[string]bool{}}
}

// folders says whether a slash-separated path and each folder above it is a folder, not a link.
func (c *realChain) folders(folder string) bool {
	if folder == "." || folder == "/" || folder == "" {
		return true
	}
	if known, found := c.known[folder]; found {
		return known
	}
	parent, _ := splitLast(folder)
	real := c.folders(parent)
	if real {
		info, err := c.root.Lstat(filepath.FromSlash(folder))
		real = err == nil && info.IsDir()
	}
	c.known[folder] = real
	return real
}

// commonDir is where a linked worktree's commondir file says its repository is, as a path inside the working folder, or nothing.
func commonDir(root *os.Root, repo agentRepo, gitDir string) string {
	text, ok := repo.readPlain("commondir", mostGitdirFile)
	if !ok {
		return ""
	}
	target := strings.TrimSpace(string(text))
	if filepath.IsAbs(target) {
		return localTo(root.Name(), target)
	}
	target = filepath.Clean(filepath.Join(gitDir, target))
	if !filepath.IsLocal(target) {
		return ""
	}
	return target
}

// looksLikeRepository says whether git would take the folder for a repository, as is_git_directory does: a HEAD, and objects and
// refs it may enter, a folder or a file anyone may execute.
func looksLikeRepository(repo agentRepo) bool {
	if !headLooksValid(repo) {
		return false
	}
	shared := repo.shared()
	for _, folder := range []string{"objects", "refs"} {
		if info, err := shared.root.Stat(folder); err != nil || !info.IsDir() && info.Mode()&0o111 == 0 {
			return false
		}
	}
	return true
}

// headLooksValid says whether git takes the repository's HEAD for one: a plain file naming a ref under refs/ or an object, or a link
// to a path under refs/.
func headLooksValid(repo agentRepo) bool {
	info, err := repo.root.Lstat("HEAD")
	switch {
	case err != nil:
		return false
	case info.Mode()&os.ModeSymlink != 0:
		target, err := repo.root.Readlink("HEAD")
		return err == nil && strings.HasPrefix(target, "refs/")
	}
	text, ok := repo.readStart("HEAD", headReadByGit)
	return ok && validHead(string(text))
}

// headReadByGit is how much of HEAD git reads to tell whether a folder is a repository, whatever the file's size.
const headReadByGit = 255

// validHead says whether git takes a HEAD file's text for a HEAD: "ref:", spaces, then a name under refs/; or an object's name.
func validHead(text string) bool {
	if ref, found := strings.CutPrefix(text, "ref:"); found {
		return strings.HasPrefix(strings.TrimLeft(ref, " \t\n\v\f\r"), "refs/")
	}
	return len(text) >= 40 && objectName(text[:40]) != "" || len(text) >= 64 && objectName(text[:64]) != ""
}

// gitdirTarget is where a .git file says its repository is kept, as a path inside root, or nothing when it says somewhere else or
// cannot be read the way git reads it. named says whether it names a place at all; git takes a .git file that does not for no
// repository.
func gitdirTarget(root *os.Root, gitFile string) (target string, named bool) {
	file, err := root.OpenFile(gitFile, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return "", false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	text, err := io.ReadAll(io.LimitReader(file, mostGitdirFile+1))
	if err != nil {
		return "", true
	}
	// Git takes "gitdir: " only at the very start, and drops only the line endings after the place named.
	target, found := strings.CutPrefix(strings.TrimRight(string(text), "\r\n"), "gitdir: ")
	switch {
	case !found:
		return "", false
	case len(text) > mostGitdirFile, target == "", strings.ContainsRune(target, 0):
		return "", true
	}
	if filepath.IsAbs(target) {
		return localTo(root.Name(), target), true
	}
	target = filepath.Clean(filepath.Join(filepath.Dir(gitFile), target))
	if !filepath.IsLocal(target) {
		return "", true
	}
	return target, true
}

// localTo is an absolute path as a path inside the folder, or nothing when it is outside. Git writes such paths with links
// resolved, so the folder is tried as it is named and with its links resolved.
func localTo(folder, target string) string {
	tries := []string{folder}
	if real, err := filepath.EvalSymlinks(folder); err == nil {
		tries = append(tries, real)
	}
	for _, base := range tries {
		if rel, err := filepath.Rel(base, target); err == nil && filepath.IsLocal(rel) {
			return filepath.Clean(rel)
		}
	}
	return ""
}

// nulRecords keeps each NUL-ended record written to it that keep says to, and holds no other.
type nulRecords struct {
	nulSplitter
	keep func(string) bool
	kept []string
}

func keeping(keep func(string) bool) *nulRecords {
	records := &nulRecords{keep: keep}
	records.take = func(record string) error {
		if records.keep(record) {
			records.kept = append(records.kept, record)
		}
		return nil
	}
	return records
}
