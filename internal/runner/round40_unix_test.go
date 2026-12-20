//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// flow: upstream moves, the turn begins (after setup), act brings pulled.txt, the agent writes own.txt.
func flow(t *testing.T, setup func(t *testing.T, up, work string), act func(t *testing.T, up, work string)) {
	t.Helper()
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	if setup != nil {
		setup(t, up, work)
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	act(t, up, work)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	own, has, whole := finish(t, dir, before)
	if !strings.Contains(whole, "own.txt") {
		t.Fatalf("diff.patch lacks own.txt")
	}
	if !has {
		t.Fatalf("no turn.patch written for an everyday flow")
	}
	if !strings.Contains(own, "own.txt") || strings.Contains(own, "pulled.txt") {
		t.Fatalf("wrong turn.patch:\n%s", own)
	}
}

func TestR40PullFF(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) { gitIn(t, w, "", "pull", "--quiet", "--ff-only") })
}
func TestR40PullRebase(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		write(t, filepath.Join(w, "c.txt"), "c\n")
		gitIn(t, w, "", "add", "-A")
		gitIn(t, w, "", "commit", "--quiet", "-m", "c")
		gitIn(t, w, "", "pull", "--quiet", "--rebase")
	})
}
func TestR40MergeOriginMain(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		write(t, filepath.Join(w, "c.txt"), "c\n")
		gitIn(t, w, "", "add", "-A")
		gitIn(t, w, "", "commit", "--quiet", "-m", "c")
		gitIn(t, w, "", "fetch", "--quiet")
		gitIn(t, w, "", "merge", "--quiet", "--no-edit", "origin/main")
	})
}
func TestR40FetchThenFFMerge(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "fetch", "--quiet")
		gitIn(t, w, "", "merge", "--quiet", "--ff-only", "origin/main")
	})
}
func TestR40ResetHardAfterFetch(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "fetch", "--quiet")
		gitIn(t, w, "", "reset", "--quiet", "--hard", "origin/main")
	})
}
func TestR40SwitchToFetchedBranch(t *testing.T) {
	flow(t, func(t *testing.T, up, w string) {
		gitIn(t, up, "", "branch", "other")
	}, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "fetch", "--quiet")
		gitIn(t, w, "", "switch", "--quiet", "other")
	})
}
func TestR40CheckoutDetachedFetched(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "fetch", "--quiet")
		gitIn(t, w, "", "checkout", "--quiet", "--detach", "origin/main")
	})
}
func TestR40LogAllRefUpdatesAlways(t *testing.T) {
	flow(t, func(t *testing.T, up, w string) { gitIn(t, w, "", "config", "core.logAllRefUpdates", "always") },
		func(t *testing.T, up, w string) { gitIn(t, w, "", "pull", "--quiet", "--ff-only") })
}
func TestR40PullNewBranchCreated(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "switch", "--quiet", "-c", "feat")
		gitIn(t, w, "", "pull", "--quiet", "--ff-only", "origin", "main")
	})
}
func TestR40BranchFromOrigin(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "fetch", "--quiet")
		gitIn(t, w, "", "switch", "--quiet", "-c", "feat", "origin/main")
	})
}
func TestR40WorktreeAddNewBranchThenPullKeepsTurnPatch(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "worktree", "add", "--quiet", "-b", "wt", filepath.Join(t.TempDir(), "wt"))
		gitIn(t, w, "", "pull", "--quiet", "--ff-only")
	})
}
func TestR40PullNoFFMerge(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		write(t, filepath.Join(w, "c.txt"), "c\n")
		gitIn(t, w, "", "add", "-A")
		gitIn(t, w, "", "commit", "--quiet", "-m", "c")
		gitIn(t, w, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	})
}
func TestR40StashPull(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		write(t, filepath.Join(w, "shared2.txt"), "x\n")
		gitIn(t, w, "", "add", "-A")
		gitIn(t, w, "", "stash", "--quiet")
		gitIn(t, w, "", "pull", "--quiet", "--ff-only")
		gitIn(t, w, "", "stash", "drop", "--quiet")
	})
}

func TestR40WorktreeAddedBeforeTurnThenPull(t *testing.T) {
	flow(t, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "worktree", "add", "--quiet", "-b", "wt", filepath.Join(t.TempDir(), "wt"))
	}, func(t *testing.T, up, w string) { gitIn(t, w, "", "pull", "--quiet", "--ff-only") })
}
