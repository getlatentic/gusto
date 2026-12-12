package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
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
// not ignore it, or one staged at the start, read from the runner's index. gone is each gitlink staged at the start whose path is
// not a folder holding a repository now: deleted, made a plain folder, or replaced by a link.
func nestedRepos(ctx context.Context, dir task.Dir, env []string, scan folderScan) (nested, gone []string, err error) {
	staged, err := stagedGitlinks(ctx, dir, env)
	if err != nil {
		return nil, nil, err
	}
	ignored, err := ignoredOf(ctx, turnGit{dir: dir, env: env}, scan.nested)
	if err != nil {
		return nil, nil, err
	}
	found := map[string]bool{}
	for _, path := range scan.nested {
		found[path] = true
		if staged[path] || !ignored[path] {
			nested = append(nested, path)
		}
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
	return nested, gone, nil
}

// stagedGitlinks is each path the runner's index holds a gitlink for: the nested repositories as last staged.
func stagedGitlinks(ctx context.Context, dir task.Dir, env []string) (map[string]bool, error) {
	records := &nulRecords{keep: func(record string) bool { return strings.HasPrefix(record, "160000 ") }}
	if err := gitTo(ctx, records, env, nil, "-C", dir.WorkingFolder(), "ls-files", "-z", "--stage"); err != nil {
		return nil, err
	}
	staged := map[string]bool{}
	for _, entry := range records.kept {
		if _, path, ok := strings.Cut(entry, "\t"); ok {
			staged[path] = true
		}
	}
	return staged, nil
}

// holdsRepository says whether path is a folder, not a link, with a .git in it.
func holdsRepository(dir task.Dir, path string) bool {
	folder := filepath.Join(workingFolderOf(dir), filepath.FromSlash(path))
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		return false
	}
	_, err := os.Lstat(filepath.Join(folder, ".git"))
	return err == nil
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
	return err
}

// stageNested writes each nested repository's gitlink into the runner's index: the commit its HEAD names, or no entry when it
// names none. A commit named in another hash than the runner's repository uses cannot be staged; it is logged and left out.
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
	for _, path := range nested {
		head := nestedHead(root, path)
		if head != "" && len(head) != objectLen {
			slog.Warn("a nested repository names its commit in another hash, so it is left out of the snapshot", "task", dir.Path(), "path", path)
			head = ""
		}
		if head == "" {
			fmt.Fprintf(&info, "0 %s\t%s\x00", strings.Repeat("0", objectLen), path)
			continue
		}
		fmt.Fprintf(&info, "160000 %s\t%s\x00", head, path)
	}
	_, err = gitOut(ctx, env, &info, "-C", dir.WorkingFolder(), "update-index", "-z", "--index-info")
	return err
}

// nestedHead is the commit a nested repository's HEAD names, read through root, so neither its .git nor the file naming where it is
// kept can lead outside the working folder.
func nestedHead(root *os.Root, path string) string {
	gitDir := filepath.Join(filepath.FromSlash(path), ".git")
	info, err := root.Lstat(gitDir)
	if err != nil {
		return ""
	}
	if info.Mode().IsRegular() {
		if gitDir = gitdirTarget(root, gitDir); gitDir == "" {
			return ""
		}
	} else if !info.IsDir() {
		return ""
	}
	kept, err := root.OpenRoot(gitDir)
	if err != nil {
		return ""
	}
	repo := agentRepo{gitDir: filepath.Join(root.Name(), gitDir), root: kept}
	defer repo.close()
	return repo.head()
}

// gitdirTarget is where a .git file says its repository is kept, as a path inside root, or nothing when it says somewhere else.
func gitdirTarget(root *os.Root, gitFile string) string {
	file, err := root.OpenFile(gitFile, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return ""
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	text, err := io.ReadAll(io.LimitReader(file, mostGitdirFile))
	target, found := strings.CutPrefix(strings.TrimSpace(string(text)), "gitdir: ")
	if err != nil || !found {
		return ""
	}
	if filepath.IsAbs(target) {
		if target, err = filepath.Rel(root.Name(), target); err != nil {
			return ""
		}
	} else {
		target = filepath.Join(filepath.Dir(gitFile), target)
	}
	target = filepath.Clean(target)
	if !filepath.IsLocal(target) {
		return ""
	}
	return target
}

// nulRecords keeps each NUL-ended record written to it that keep says to, and holds no other.
type nulRecords struct {
	keep    func(string) bool
	partial []byte
	kept    []string
}

func (n *nulRecords) Write(p []byte) (int, error) {
	data := append(n.partial, p...)
	for {
		end := bytes.IndexByte(data, 0)
		if end < 0 {
			break
		}
		if record := string(data[:end]); n.keep(record) {
			n.kept = append(n.kept, record)
		}
		data = data[end+1:]
	}
	n.partial = append([]byte(nil), data...)
	return len(p), nil
}
