package runner

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostListedFolders is how many folders' listings a caseChecker keeps at once; the index lists a folder's paths together, so few
// are needed.
const mostListedFolders = 1024

// dropCaseRenamed takes out of the runner's index each path the working folder now holds in another case, so staging writes the
// name the folder has. On a file system that ignores case git keeps the indexed name of a file renamed by case only.
func dropCaseRenamed(ctx context.Context, dir task.Dir, env []string) error {
	if ignores, _ := gitLine(ctx, env, "config", "--bool", "core.ignorecase"); ignores != "true" {
		return nil
	}
	root, err := os.OpenRoot(workingFolderOf(dir))
	if err != nil {
		return err
	}
	defer root.Close()
	checker := &caseChecker{root: root, listed: map[string]map[string]bool{}}
	if err := gitTo(ctx, checker, env, nil, "ls-files", "-z"); err != nil || len(checker.renamed) == 0 {
		return err
	}
	_, err = gitOut(ctx, env, strings.NewReader(strings.Join(checker.renamed, "\x00")+"\x00"), "update-index", "-z",
		"--force-remove", "--stdin")
	return err
}

// caseChecker reads the index's paths, as ls-files -z writes them, and keeps each whose name, or a folder's above it, the working
// folder holds only in another case.
type caseChecker struct {
	root    *os.Root
	listed  map[string]map[string]bool
	partial []byte
	renamed []string
}

func (c *caseChecker) Write(p []byte) (int, error) {
	c.partial = append(c.partial, p...)
	for {
		end := bytes.IndexByte(c.partial, 0)
		if end < 0 {
			return len(p), nil
		}
		if name := string(c.partial[:end]); c.inOtherCase(name) {
			c.renamed = append(c.renamed, name)
		}
		c.partial = c.partial[end+1:]
	}
}

// inOtherCase says whether a part of the path is missing from its folder by its exact name but there in another case.
func (c *caseChecker) inOtherCase(name string) bool {
	folder := "."
	for _, part := range strings.Split(name, "/") {
		names := c.listing(folder)
		if !names[part] {
			return names[strings.ToLower(part)+"\x00"]
		}
		folder = path.Join(folder, part)
	}
	return false
}

// listing is the names in a folder, each also kept lowered and marked with a NUL so a name in any case is found; none when the
// folder cannot be read.
func (c *caseChecker) listing(folder string) map[string]bool {
	if names, found := c.listed[folder]; found {
		return names
	}
	if len(c.listed) >= mostListedFolders {
		clear(c.listed)
	}
	names := map[string]bool{}
	entries, _ := fs.ReadDir(c.root.FS(), folder)
	for _, entry := range entries {
		names[entry.Name()] = true
		names[strings.ToLower(entry.Name())+"\x00"] = true
	}
	c.listed[folder] = names
	return names
}
