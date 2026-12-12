package runner

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostNestedConfig is the largest configuration a nested repository may have for the runner to stage it.
const mostNestedConfig = 1 << 20

// unsafeNested is each repository nested in the working folder whose configuration git could not read without risk while staging
// it: one kept elsewhere, as a gitdir file says, or one whose configuration is not a plain file or includes another, which could
// be a FIFO that never answers. Staging such a repository reads its configuration, so it is left out of the snapshot, as a
// pathspec that excludes it, and logged; it is the agent's own, and only the commit it is on goes unrecorded.
func unsafeNested(ctx context.Context, dir task.Dir, env []string) ([]string, error) {
	untracked, err := gitOut(ctx, env, nil, "-C", dir.WorkingFolder(), "ls-files", "-z", "-o", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	staged, err := gitOut(ctx, env, nil, "-C", dir.WorkingFolder(), "ls-files", "-z", "--stage")
	if err != nil {
		return nil, err
	}
	var excluded []string
	for _, path := range nestedPaths(untracked, staged) {
		if !safeNested(filepath.Join(dir.WorkingFolder(), filepath.FromSlash(path))) {
			slog.Warn("a nested repository whose configuration is not safe to read is left out of the snapshot", "task", dir.Path(), "path", path)
			excluded = append(excluded, ":(exclude,literal)"+path)
		}
	}
	return excluded, nil
}

// nestedPaths is each nested repository ls-files names: an untracked one, which it lists with a trailing slash, and a staged one,
// whose mode is a gitlink's.
func nestedPaths(untracked, staged []byte) []string {
	var paths []string
	for _, path := range splitNul(untracked) {
		if strings.HasSuffix(path, "/") {
			paths = append(paths, strings.TrimSuffix(path, "/"))
		}
	}
	for _, entry := range splitNul(staged) {
		if meta, path, found := strings.Cut(entry, "\t"); found && strings.HasPrefix(meta, "160000 ") {
			paths = append(paths, path)
		}
	}
	return paths
}

// safeNested is a nested repository kept in its own .git directory, whose configuration is missing or a plain file of its own that
// includes nothing.
func safeNested(folder string) bool {
	gitDir := filepath.Join(folder, ".git")
	if info, err := os.Lstat(gitDir); err != nil || !info.IsDir() {
		return false
	}
	config := filepath.Join(gitDir, "config")
	info, err := os.Lstat(config)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > mostNestedConfig {
		return false
	}
	text, err := os.ReadFile(config)
	return err == nil && !strings.Contains(strings.ToLower(string(text)), "include")
}
