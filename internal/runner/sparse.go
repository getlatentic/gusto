package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// mostAgentIndex is the largest index of the agent's the runner copies to read which files a sparse checkout leaves out.
const mostAgentIndex = 1 << 30

// skipWorktree is each of the paths the agent's index marks skip-worktree, as a sparse checkout marks the files it leaves out of
// the folder. The index is copied and read by the runner's own git, so nothing of the agent's runs. A repository that has no
// sparse-checkout file marks none, and is not read.
func skipWorktree(ctx context.Context, g turnGit, repo agentRepo, paths map[string]bool) (map[string]bool, error) {
	if len(paths) == 0 || repo.root == nil {
		return nil, nil
	}
	if _, err := repo.root.Lstat(filepath.Join("info", "sparse-checkout")); err != nil {
		return nil, nil
	}
	copied := filepath.Join(objectsOf(g.dir), "agent-index")
	defer os.Remove(copied)
	if _, _, ok := repo.copyPlain("index", copied, mostAgentIndex); !ok {
		return nil, nil
	}
	empty := filepath.Join(objectsOf(g.dir), "empty")
	if err := os.MkdirAll(empty, 0o700); err != nil {
		return nil, err
	}
	marked := keeping(func(record string) bool {
		path, found := strings.CutPrefix(record, "S ")
		return found && paths[path]
	})
	env := withVars(g.env, "GIT_INDEX_FILE="+copied, "GIT_WORK_TREE="+empty)
	if err := gitTo(ctx, marked, env, nil, "ls-files", "-t", "-z"); err != nil {
		return nil, err
	}
	skipped := map[string]bool{}
	for _, record := range marked.kept {
		skipped[strings.TrimPrefix(record, "S ")] = true
	}
	return skipped, nil
}
