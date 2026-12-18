package runner

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// mostMadeCommits is how many of the agent's own commits made before a pull are read to find the one it stood on.
const mostMadeCommits = 4096

// withOwnWorkAsTheyStarted takes the agent's own work back out of what was brought. An upstream that squash-merged the agent's
// pushed work brings a commit holding the agent's change, so the base holds it; it is the turn's, as the agent made it. The base is
// three-way merged back toward the turn's start from the agent's own commit before the pull: that commit's change is undone in the
// base, where the base holds it as the agent made it or as a copy, and left alone where it does not, as a change both sides made
// alike merges to one. What others changed in the same files stays. A merge that conflicts cannot tell the agent's work from what was brought, so no turn.patch is written.
func withOwnWorkAsTheyStarted(ctx context.Context, g turnGit, before Start, base string, end turnEnd) (string, error) {
	if len(end.made) == 0 {
		return base, nil
	}
	if len(end.made) > mostMadeCommits {
		return "", fmt.Errorf("the agent made %d commits before a pull, more than the %d the runner reads", len(end.made), mostMadeCommits)
	}
	own, err := withoutDescendantsOf(ctx, g, end.made, end.tips)
	if err != nil {
		return "", err
	}
	tip, err := latestOf(ctx, g, own)
	if err != nil || tip == "" {
		return base, err
	}
	tree, err := gitOut(ctx, g.env, nil, "rev-parse", "--verify", "--quiet", tip+"^{tree}")
	if err != nil {
		return base, nil
	}
	merged, conflicted, err := mergeTree(ctx, g, base, before.Tree, end.after, strings.TrimSpace(string(tree)))
	if err != nil {
		return "", err
	}
	if len(conflicted) > 0 {
		return "", fmt.Errorf("the agent's own work and what was brought change %s in ways that cannot be told apart", conflicted[0])
	}
	return merged, nil
}

// withoutDescendantsOf is the commits that do not stand on one of the brought tips: a commit the agent made after taking in what
// was brought, as the merge that resolved a conflicting pull is, holds it.
func withoutDescendantsOf(ctx context.Context, g turnGit, commits, tips []string) ([]string, error) {
	if len(tips) == 0 {
		return commits, nil
	}
	var asked strings.Builder
	for _, commit := range commits {
		asked.WriteString(commit + "\n")
	}
	for _, tip := range tips {
		asked.WriteString("^" + tip + "\n")
	}
	output, err := gitOut(ctx, g.env, strings.NewReader(asked.String()), "rev-list", "--ancestry-path", "--ignore-missing", "--stdin")
	if err != nil {
		return nil, err
	}
	standing := map[string]bool{}
	for _, name := range strings.Fields(string(output)) {
		standing[name] = true
	}
	return slices.DeleteFunc(slices.Clone(commits), func(commit string) bool { return standing[commit] }), nil
}

// latestOf is the one of commits that no other of them is a descendant of, when git lists them newest first; else nothing.
func latestOf(ctx context.Context, g turnGit, commits []string) (string, error) {
	output, err := gitOut(ctx, g.env, strings.NewReader(strings.Join(commits, "\n")+"\n"), "rev-list", "--topo-order",
		"--max-count=1", "--ignore-missing", "--stdin")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(string(output)), nil
}
