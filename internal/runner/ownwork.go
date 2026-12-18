package runner

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
)

// mostMadeCommits is how many of the agent's own commits are read for the paths they touched, and mostMadePaths how many paths;
// past either, the turn's own changes are not told apart.
const (
	mostMadeCommits = 4096
	mostMadePaths   = 1 << 16
)

// withOwnWorkAsTheyStarted takes each path the agent's own commits changed this turn before a pull, and that what was brought
// changed to the same result, back to how the turn found it. An upstream that squash-merged the agent's pushed work brings a new
// commit holding the agent's change, so the base already holds it; the change is still the turn's, as the agent made it.
func withOwnWorkAsTheyStarted(ctx context.Context, g turnGit, before Start, base string, end turnEnd) (string, error) {
	if len(end.made) == 0 {
		return base, nil
	}
	if len(end.made) > mostMadeCommits {
		return "", fmt.Errorf("the agent made %d commits, more than the %d the runner reads", len(end.made), mostMadeCommits)
	}
	touched, err := pathsTouchedBy(ctx, g, end.made)
	if err != nil || len(touched) == 0 {
		return base, err
	}
	restore, err := startedAndBaseHoldAlike(ctx, g, before, base, end.after, touched)
	if err != nil || len(restore) == 0 {
		return base, err
	}
	var info bytes.Buffer
	for _, entry := range restore {
		// The turn's start holds the path as the first side says; mode 000000 takes it out where the start held none.
		fmt.Fprintf(&info, "%s %s\t%s\x00", entry.mode, entry.object, entry.path)
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
}

// startedAndBaseHoldAlike is each of the touched paths the turn changed, from its start to its end, that the base already holds as
// it ends.
func startedAndBaseHoldAlike(ctx context.Context, g turnGit, before Start, base, after string, touched map[string]bool) ([]rawEntry, error) {
	whole, err := g.changes(ctx, before.Tree, after)
	if err != nil {
		return nil, err
	}
	differs, err := g.changes(ctx, base, after)
	if err != nil {
		return nil, err
	}
	differing := map[string]bool{}
	for _, entry := range differs {
		differing[entry.path] = true
	}
	return slices.DeleteFunc(whole, func(entry rawEntry) bool { return !touched[entry.path] || differing[entry.path] }), nil
}

// pathsTouchedBy is each path the commits changed from their first parent, as `diff-tree --stdin -r -z` lists them.
func pathsTouchedBy(ctx context.Context, g turnGit, commits []string) (map[string]bool, error) {
	touched := &touchedPaths{paths: map[string]bool{}}
	touched.take = touched.field
	names := slices.Clone(commits)
	slices.Sort(names)
	err := gitTo(ctx, touched, g.env, strings.NewReader(strings.Join(names, "\n")+"\n"), "diff-tree", "--stdin", "-r", "-z",
		"--no-renames", "--root", "--ignore-missing")
	return touched.paths, err
}

// touchedPaths reads `diff-tree --stdin -r -z` output: for each commit, its name, then a ":mode mode object object status" field and
// the path for each file it changed, each ended by NUL.
type touchedPaths struct {
	nulSplitter
	paths   map[string]bool
	waiting bool
}

func (t *touchedPaths) field(field string) error {
	if strings.HasPrefix(field, ":") && !t.waiting {
		t.waiting = true
		return nil
	}
	if !t.waiting {
		return nil
	}
	t.waiting = false
	if len(t.paths) >= mostMadePaths {
		return errTooManyEntries
	}
	t.paths[field] = true
	return nil
}
