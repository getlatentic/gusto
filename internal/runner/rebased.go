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

// mostRebaseChecks is how many times git is asked about a pulled commit and a rebase, over the whole turn; a turn with more is not
// told which commits its rebases left behind, so it keeps them all, as one of no rebase does.
const mostRebaseChecks = 256

// rebaseChecks counts the questions asked of git.
type rebaseChecks struct{ left int }

// ask says whether one more question may be asked, and counts it.
func (c *rebaseChecks) ask() bool {
	c.left--
	return c.left >= 0
}

// notRebasedAway is each commit a pull or merge moved the head onto, less those a later rebase left behind: one that rebase's new
// base does not hold and the head does not reach was dropped by it, as a rebase onto a rewritten upstream drops the commit the
// rewrite replaced, and is not something the pull brought.
func notRebasedAway(ctx context.Context, g turnGit, head string, since sinceStart) []string {
	if len(since.rebased) == 0 {
		return since.checkedOut
	}
	headTree, err := gitLine(ctx, g.env, "rev-parse", "--verify", "-q", head+"^{tree}")
	if err != nil {
		return since.checkedOut
	}
	moved := since.checkedOut[:len(since.checkedOut)-len(since.merges)]
	checks := &rebaseChecks{left: mostRebaseChecks}
	left := map[string]bool{}
	for _, commit := range moved {
		if _, asked := left[commit]; asked {
			continue
		}
		// Each branch's log and the HEAD log name a commit, so the first time it is named is when the head was moved onto it.
		gone, ok := leftBehind(ctx, g, checks, head, headTree, commit, slices.Index(moved, commit), since.rebased)
		if !ok {
			return since.checkedOut
		}
		left[commit] = gone
	}
	var kept []string
	for _, commit := range since.checkedOut {
		if !left[commit] {
			kept = append(kept, commit)
		}
	}
	return kept
}

// leftBehind says whether a rebase that began after the at-th commit moved off it for a base that does not hold it, with the head
// neither reaching it nor holding its changes, as a replay of it would. It is not ok when more is asked of git than is allowed.
func leftBehind(ctx context.Context, g turnGit, checks *rebaseChecks, head, headTree, commit string, at int, rebased []rebaseStart) (gone, ok bool) {
	for _, each := range rebased {
		if each.at <= at {
			continue
		}
		if !checks.ask() {
			return false, false
		}
		if !holds(ctx, g.env, each.commit, commit) {
			gone = true
			break
		}
	}
	if !gone {
		return false, true
	}
	if !checks.ask() || !checks.ask() {
		return false, false
	}
	return !holds(ctx, g.env, head, commit) && !alreadyHolds(ctx, g, head, headTree, commit), true
}

// holds says whether a commit has another as an ancestor, or is it.
func holds(ctx context.Context, env []string, commit, ancestor string) bool {
	_, err := gitOut(ctx, env, nil, "merge-base", "--is-ancestor", ancestor, commit)
	return err == nil
}
