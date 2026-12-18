package runner

import (
	"context"
	"slices"
)

// rebaseStart is a rebase's first entry in the HEAD log: the commit it moved the head onto, and how many commits the log had
// moved the head onto before it.
type rebaseStart struct {
	at     int
	commit string
}

// notRebasedAway is each commit a pull or merge moved the head onto, less those a later rebase left behind: one that rebase's new
// base does not hold and the head does not reach was dropped by it, as a rebase onto a rewritten upstream drops the commit the
// rewrite replaced, and is not something the pull brought.
func notRebasedAway(ctx context.Context, g turnGit, head string, since sinceStart) []string {
	headTree, err := gitLine(ctx, g.env, "rev-parse", "--verify", "-q", head+"^{tree}")
	if err != nil {
		return since.checkedOut
	}
	moved := since.checkedOut[:len(since.checkedOut)-len(since.merges)]
	var kept []string
	for _, commit := range since.checkedOut {
		// Each branch's log and the HEAD log name a commit, so the first time it is named is when the head was moved onto it.
		first := slices.Index(moved, commit)
		if first >= 0 && leftBehind(ctx, g, head, headTree, commit, first, since.rebased) {
			continue
		}
		kept = append(kept, commit)
	}
	return kept
}

// leftBehind says whether a rebase that began after the at-th commit moved off it for a base that does not hold it, with the head
// neither reaching it nor holding its changes, as a replay of it would.
func leftBehind(ctx context.Context, g turnGit, head, headTree, commit string, at int, rebased []rebaseStart) bool {
	later := slices.IndexFunc(rebased, func(each rebaseStart) bool { return each.at > at && !holds(ctx, g.env, each.commit, commit) })
	return later >= 0 && !holds(ctx, g.env, head, commit) && !alreadyHolds(ctx, g, head, headTree, commit)
}

// holds says whether a commit has another as an ancestor, or is it.
func holds(ctx context.Context, env []string, commit, ancestor string) bool {
	_, err := gitOut(ctx, env, nil, "merge-base", "--is-ancestor", ancestor, commit)
	return err == nil
}
