package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// OwnPatch is the turn's own changes, written beside diff.patch when the working folder's repository took in commits somebody made
// before the turn began: a pull, a merge or a rebase brought those commits' changes, and the turn did not write them. It is a view
// for the reader, built from what the agent's repository says; diff.patch stays the whole difference, for the record and for
// shipping.
const OwnPatch = "turn.patch"

// Start is the working folder as a turn found it.
type Start struct {
	// Tree is the working folder as a git tree.
	Tree string
	// Head is the commit the working folder's own repository had checked out, or nothing when it had none.
	Head string
	At   time.Time
}

// Most commits the head may have moved onto, and most ends of what was brought, for the turn's own changes to be told apart: past
// them the turn has only its whole difference.
const (
	mostCommits = 100_000
	mostTips    = 32
)

// headOf is the commit the working folder's repository has checked out, read without running git in it.
func headOf(workingFolder string) string {
	repo, ok := openAgentRepo(workingFolder)
	if !ok {
		return ""
	}
	defer repo.close()
	return repo.head()
}

// writeOwnPatch writes OwnPatch when the repository's head moved onto commits brought from elsewhere. Not being able to tell is not
// a failed turn: diff.patch, of whole bytes, still says everything, so it is logged.
func writeOwnPatch(dir task.Dir, before Start, after string, whole int64) {
	repo, ok := openAgentRepo(dir.WorkingFolder())
	if !ok {
		return
	}
	defer repo.close()
	now := repo.head()
	if now == "" || now == before.Head {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitDeadline)
	defer cancel()
	if err := ownPatch(ctx, dir, repo, before, now, after, whole); err != nil {
		slog.Warn("what a pull brought into a turn could not be told apart", "task", dir.Path(), "error", err)
	}
}

func ownPatch(ctx context.Context, dir task.Dir, repo agentRepo, before Start, now, after string, whole int64) error {
	objects, own := repo.objects()
	if !own {
		return errors.New("the repository's objects are not all its own")
	}
	if err := borrowShallow(dir, repo); err != nil {
		return err
	}
	env := withVars(ownRepository(dir), "GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects)
	brought, err := broughtCommits(ctx, env, before, now, repo.fetched())
	if err != nil || len(brought) == 0 {
		return err
	}
	tips := tipsOf(brought)
	if len(tips) > mostTips {
		return fmt.Errorf("what was brought ends at %d commits, more than %d", len(tips), mostTips)
	}
	base, err := turnBase(ctx, dir, env, before, tips, after)
	if err != nil {
		return err
	}
	// The turn's own changes are the whole difference less what was brought, so they are not much larger than it; a patch that is
	// comes from objects made to unpack into more than the folder holds.
	return writePatch(ctx, dir, OwnPatch, env, 2*whole+1<<20, base, after)
}

// borrowShallow gives the runner's repository the shallow clone's list of commits whose parents it lacks, so git stops there
// instead of failing on a parent it cannot read.
func borrowShallow(dir task.Dir, repo agentRepo) error {
	text, ok := repo.readPlain("shallow", mostRefsFile)
	if !ok {
		return nil
	}
	var names []string
	for _, line := range strings.Fields(string(text)) {
		if objectName(line) != "" {
			names = append(names, line)
		}
	}
	return os.WriteFile(filepath.Join(objectsOf(dir), "shallow"), []byte(strings.Join(names, "\n")+"\n"), 0o644)
}

// commit is a commit the head moved onto, with its parents.
type commit struct {
	name    string
	parents []string
}

// broughtCommits is each commit the head moved onto that a fetch left a name for and that was made before the turn began, newest
// first. A commit the agent made and pushed is fetched too, so the time keeps it the agent's; a commit the agent backdated but kept
// to itself is not fetched, so it stays the agent's as well. Both are what the agent's repository says, which the agent can write;
// the reader is shown what the whole difference has that this leaves out.
func broughtCommits(ctx context.Context, env []string, before Start, now string, fetched []string) ([]commit, error) {
	if len(fetched) == 0 {
		return nil, nil
	}
	var notBefore []string
	if before.Head != "" {
		notBefore = []string{"^" + before.Head}
	}
	limit := "--max-count=" + strconv.Itoa(mostCommits+1)
	reached, err := gitOut(ctx, env, strings.NewReader(strings.Join(append(fetched, notBefore...), "\n")+"\n"),
		"rev-list", limit, "--ignore-missing", "--stdin")
	if err != nil {
		return nil, err
	}
	fromFetch := map[string]bool{}
	for _, name := range strings.Fields(string(reached)) {
		fromFetch[name] = true
	}
	output, err := gitOut(ctx, env, nil, append([]string{"rev-list", limit, "--topo-order", "--timestamp", "--parents", now}, notBefore...)...)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(fromFetch) > mostCommits || len(lines) > mostCommits {
		return nil, fmt.Errorf("the head moved onto more than %d commits", mostCommits)
	}
	var brought []commit
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 || !fromFetch[fields[1]] {
			continue
		}
		if made, err := strconv.ParseInt(fields[0], 10, 64); err == nil && made < before.At.Unix() {
			brought = append(brought, commit{name: fields[1], parents: fields[2:]})
		}
	}
	return brought, nil
}

// tipsOf is each brought commit no other brought commit has as a parent: the ends of what was brought.
func tipsOf(brought []commit) []string {
	parent := map[string]bool{}
	for _, each := range brought {
		for _, p := range each.parents {
			parent[p] = true
		}
	}
	var tips []string
	for _, each := range brought {
		if !parent[each.name] {
			tips = append(tips, each.name)
		}
	}
	return tips
}
