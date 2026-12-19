//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// R55: the agent cherry-picks a commit it fetched, then pulls or merges what it fetched. Both are what upstream brought, not the
// turn's changes, as the cherry-pick alone is.
func TestR55CherryPickFetchedThenPull(t *testing.T) {
	afters := map[string][]string{
		"none":         nil,
		"pull-merge":   {"pull", "--quiet", "--no-rebase", "--no-edit"},
		"merge-origin": {"merge", "--quiet", "--no-edit", "origin/main"},
		"pull-rebase":  {"pull", "--quiet", "--rebase"},
		"ff-only":      {"merge", "--quiet", "--ff-only", "origin/main"},
	}
	for name, after := range afters {
		t.Run(name, func(t *testing.T) {
			up, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			before, err := runner.Snapshot(dir)
			must(t, err)
			upstreamMoves(t, up)
			sh(t, work, "fetch", "--quiet")
			sh(t, work, "cherry-pick", "origin/main")
			if after != nil {
				gitTry(work, after...)
			}
			own, has, whole := done(t, dir, before)
			if has && strings.Contains(own, "pulled.txt") {
				t.Errorf("turn.patch holds the fetched commit's file:\n%s\nwhole:\n%s", own, whole)
			}
		})
	}
}

func gitTry(folder string, args ...string) { r55Git(folder, "", args...) }

// r55Git runs git and reports whether it succeeded; a failure is part of the workflow, as a conflict is.
func r55Git(folder, when string, args ...string) bool {
	command := exec.Command("git", append([]string{"-C", folder, "-c", "user.name=x", "-c", "user.email=x@example.com", "-c", "core.editor=true"}, args...)...)
	command.Env = append(os.Environ(), "GIT_EDITOR=true", "GIT_MERGE_AUTOEDIT=no")
	if when != "" {
		command.Env = append(command.Env, "GIT_COMMITTER_DATE="+when, "GIT_AUTHOR_DATE="+when)
	}
	return command.Run() == nil
}
