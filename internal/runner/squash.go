package runner

import (
	"context"
	"slices"
)

// squashedIn is each of the candidates, commits the last fetch named, whose changes the head already holds though it does not reach
// them: a squash merge, which leaves a commit of the agent's with one parent and, once committed, nothing else that names what it
// took in. Each is merged into the head as git merges, its files checked to fit first, and counts when that changes nothing. Only
// the first mostTips candidates are tried. A candidate whose subject is that of a commit the agent cherry-picked was picked, which is
// the agent's own work, and is not tried.
func squashedIn(ctx context.Context, g turnGit, head string, candidates []string, firstAfter string, picked []string) []string {
	candidates = candidates[:min(len(candidates), mostTips)]
	headTree, err := gitLine(ctx, g.env, "rev-parse", "--verify", "-q", head+"^{tree}")
	if err != nil {
		return nil
	}
	// A candidate the agent's commits held before the fetch is a copy upstream took of them, not a squash merge of what was fetched.
	var before string
	var beforeTree string
	if firstAfter != "" {
		before = firstAfter + "^"
		beforeTree, _ = gitLine(ctx, g.env, "rev-parse", "--verify", "-q", before+"^{tree}")
	}
	var squashed []string
	for _, candidate := range candidates {
		if subject, err := gitLine(ctx, g.env, "log", "-1", "--format=%s", candidate); err == nil && slices.Contains(picked, subject) {
			continue
		}
		if beforeTree != "" && alreadyHolds(ctx, g, before, beforeTree, candidate) {
			continue
		}
		if alreadyHolds(ctx, g, head, headTree, candidate) {
			squashed = append(squashed, candidate)
		}
	}
	return squashed
}

// alreadyHolds says whether merging a commit the head does not reach into the head leaves the head's tree as it is. Renames are
// not looked for: a deletion the head holds beside a similar file added would otherwise read as a rename and conflict with it.
func alreadyHolds(ctx context.Context, g turnGit, head, headTree, candidate string) bool {
	if _, err := gitOut(ctx, g.env, nil, "merge-base", "--is-ancestor", candidate, head); err == nil {
		return false
	}
	bases, err := mergeBases(ctx, g, head, candidate)
	if err != nil || len(bases) != 1 {
		return false
	}
	if g.filesFit(ctx, bases[0], candidate) != nil || g.filesFit(ctx, bases[0], head) != nil {
		return false
	}
	merged, err := gitLine(ctx, g.env, "merge-tree", "--write-tree", "--no-messages", "-X", "no-renames", head, candidate)
	return err == nil && merged == headTree
}
