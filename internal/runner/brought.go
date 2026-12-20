package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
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
	// Refs is the commit each of that repository's refs named: what an earlier turn made or fetched.
	Refs []string
	At   time.Time
	// Files is how many files the runner staged at the start.
	Files int
	// Unrecorded names the file at the top of the folder that kept it from being staged at the start, when one did.
	Unrecorded string
	// Logs is how long the agent's HEAD and branch logs were at the start.
	Logs LogMarks
	// Merging is each commit a merge left uncommitted when the turn began was taking in: an earlier turn's, not this one's.
	Merging []string
	// LeftOut is each path the start's snapshot left out, up to mostStartLeftOut of them: the end's leaves them out too, or what
	// was there all along would read as the turn's new files.
	LeftOut []string
}

// mostStartLeftOut is how many of the paths the start's snapshot left out a Start keeps.
const mostStartLeftOut = 1 << 16

// Most commits the head may have moved onto, and most ends of what was brought, for the turn's own changes to be told apart: past
// them the turn has only its whole difference.
const (
	mostCommits = 100_000
	mostTips    = 32
)

// repoStart is what the working folder's repository says as a turn begins: the commit it has checked out, the commit each of its
// refs names, how long its logs are, and the commits a merge it has not committed is taking in, read without running git in it.
func repoStart(ctx context.Context, workingFolder string, at time.Time) Start {
	repo, ok := openAgentRepo(workingFolder)
	if !ok {
		return Start{At: at}
	}
	defer repo.close()
	return Start{Head: repo.head(ctx), Refs: repo.tips(ctx), At: at, Logs: repo.logMarks(), Merging: repo.merging()}
}

// merging is each commit a merge not yet committed is taking in, as MERGE_HEAD or a squash merge's message names them.
func (a agentRepo) merging() []string {
	return append(a.mergeHeads(), a.squashHeads()...)
}

// writeOwnPatch writes OwnPatch when the repository's head moved onto commits brought from elsewhere. Not being able to tell is not
// a failed turn: diff.patch, of whole bytes, still says everything, so it is logged.
func writeOwnPatch(dir task.Dir, before Start, after string, whole int64, scan folderScan) {
	repo, ok := openAgentRepo(dir.WorkingFolder())
	if !ok {
		return
	}
	defer repo.close()
	ctx, cancel := context.WithTimeout(context.Background(), gitDeadline)
	defer cancel()
	now, merging := repo.head(ctx), slices.DeleteFunc(repo.merging(), func(head string) bool {
		return slices.Contains(before.Merging, head)
	})
	if now == "" || now == before.Head && len(merging) == 0 && !repo.pulledSince(ctx, before) {
		return
	}
	// The logs are what tell the agent's own commits from fetched ones; with them cut short there is no telling the turn's apart.
	if repo.logsCut(ctx, before.Logs) || now != before.Head && repo.logsMiss(ctx, now) {
		slog.Warn("the agent's HEAD log was cut short, or does not name where the head is, so what a pull brought is not told apart", "task", dir.Path())
		return
	}
	if err := ownPatch(ctx, dir, repo, before, ownEnd{heads: append([]string{now}, merging...), after: after, whole: whole, scan: scan}); err != nil {
		slog.Warn("what a pull brought into a turn could not be told apart", "task", dir.Path(), "error", err)
	}
}

// pulledSince says whether the HEAD log says a pull or merge moved the head, or made a merge, since at.
func (a agentRepo) pulledSince(ctx context.Context, before Start) bool {
	objects, own := a.objects(ctx)
	if !own {
		return false
	}
	log := a.headLogSince(ctx, before, objects)
	return len(log.movedOnto) > 0 || len(log.merges) > 0
}

// ownEnd is how a turn ended, as its own patch is written from: the commit its repository has checked out, then any a merge not yet
// committed is taking in; the working folder as a tree; how large the whole difference is; and what the folder scan found.
type ownEnd struct {
	heads []string
	after string
	whole int64
	scan  folderScan
}

// ownPatch writes OwnPatch: the difference from what the turn found, with what was brought merged in, to how it ended.
func ownPatch(ctx context.Context, dir task.Dir, repo agentRepo, before Start, end ownEnd) error {
	env, since, err := borrowObjects(ctx, dir, repo, before)
	if err != nil {
		return err
	}
	files, err := indexEntries(dir)
	if err != nil {
		return err
	}
	g := turnGit{dir: dir, env: env, mostFile: mostFile(end.whole), mostEntries: mostEntriesFor(before.Files + files), skip: skipped(end.scan), repo: repo,
		hashLen: len(end.heads[0]) / 2}
	// What a pull checked out is brought even when the head was moved off it again, as a reset that kept the files does.
	fetchedHeads, firstAfter := repo.fetchedBeforeCommit(since.timed)
	squashed := squashedIn(ctx, g, end.heads[0], fetchedHeads, firstAfter, since.picked)
	heads := append(append(slices.Clip(end.heads), squashed...), notRebasedAway(ctx, g, end.heads[0], since)...)
	heads = append(heads, since.resetOnto...)
	tips, bases, err := broughtTips(ctx, env, before, heads, since)
	if err != nil || len(tips) == 0 {
		return err
	}
	base, err := turnBase(ctx, g, before, turnEnd{now: end.heads[0], tips: tips, bases: bases, merges: since.merges,
		made: since.madeBeforePull, replayed: since.replayed, after: end.after, resetOnly: movedByResetOnly(end.heads[0], since)})
	if err != nil {
		return err
	}
	if err := g.filesFit(ctx, base, end.after); err != nil {
		return err
	}
	// The turn's own changes are the whole difference less what was brought, so they are not much larger than it; a patch that is
	// comes from objects made to unpack into more than the folder holds.
	return writePatch(ctx, dir, OwnPatch, env, 2*end.whole+1<<20, base, end.after)
}

// borrowObjects is the environment in which the runner's git reads the agent's objects, once it has checked they are all the
// agent's own, and each commit a fetch, pull or merge since the turn began left a name for.
func borrowObjects(ctx context.Context, dir task.Dir, repo agentRepo, before Start) ([]string, sinceStart, error) {
	objects, own := repo.objects(ctx)
	if !own {
		return nil, sinceStart{}, errors.New("the repository's objects are not all its own")
	}
	if err := borrowShallow(dir, repo); err != nil {
		return nil, sinceStart{}, err
	}
	env := withVars(ownObjects(dir), "GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects)
	since, err := fetchedOrPulled(ctx, env, repo, before, objects)
	return env, since, err
}

// broughtTips is the ends of what the heads took in that was brought, at most mostTips of them. When a brought commit stands on one
// the agent made, as one pulled on top of the agent's pushed commit does, a tip's history holds the agent's work; then each brought
// commit is given instead, oldest first, to be taken in as its own change, with the parent each is that change from.
func broughtTips(ctx context.Context, env []string, before Start, heads []string, since sinceStart) ([]string, []string, error) {
	brought, own, err := broughtCommits(ctx, env, before, heads, since)
	if err != nil || len(brought) == 0 {
		return nil, nil, err
	}
	tips, bases := newestFirst(tipsOf(brought), since.checkedOut), []string(nil)
	if standsOnOwn(brought, own) {
		tips, bases = oldestFirst(brought, own)
	}
	if len(tips) > mostTips {
		return nil, nil, fmt.Errorf("what was brought is %d commits to take in, more than %d", len(tips), mostTips)
	}
	return tips, bases, nil
}

// standsOnOwn says whether a brought commit has a parent the turn's lines hold that was not brought.
func standsOnOwn(brought []commit, own map[string]bool) bool {
	for _, each := range brought {
		for _, parent := range each.parents {
			if own[parent] {
				return true
			}
		}
	}
	return false
}

// oldestFirst is the brought commits' names with each after its parents, the commits being newest first in topological order, and
// the parent each brings its change from: one the agent made, as an upstream merge of the agent's pushed branch has, so that work
// stays the agent's; else its first.
func oldestFirst(brought []commit, own map[string]bool) (names, bases []string) {
	for at := len(brought) - 1; at >= 0; at-- {
		each := brought[at]
		base := ""
		if len(each.parents) > 0 {
			base = each.parents[0]
		}
		if mine := slices.IndexFunc(each.parents, func(parent string) bool { return own[parent] }); mine >= 0 {
			base = each.parents[mine]
		}
		names, bases = append(names, each.name), append(bases, base)
	}
	return names, bases
}

// namedIn is the commits of the first list that the second names.
func namedIn(commits, names []string) []string {
	known := make(map[string]bool, len(names))
	for _, name := range names {
		known[name] = true
	}
	return slices.DeleteFunc(slices.Clone(commits), func(commit string) bool { return !known[commit] })
}

// fetchedOrPulled is each commit a fetch left a name for, or the HEAD log says a pull or merge since the turn began took in.
// sinceStart is what the agent's repository says came since the turn began: each commit a fetch, pull or merge left a name for,
// and each commit the agent made.
type sinceStart struct {
	fetched []string
	made    map[string]bool
	// checkedOut is each commit a pull or merge moved the head onto, or made.
	checkedOut []string
	// merges is each merge commit the agent made.
	merges []string
	// madeBeforePull is each commit the agent made before a pull or merge that came after it.
	madeBeforePull []string
	// picked is the subject of each commit the agent cherry-picked.
	picked []string
	// rebased is where each rebase began in the commits a pull moved the head onto, and the commit it moved the head onto.
	rebased []rebaseStart
	// replayed is each commit a rebase made by replaying one.
	replayed map[string]bool
	// timed is the agent's commits with the time of each.
	timed []madeCommit
	// resetOnto is each fetched commit a reset or a checkout moved the head onto.
	resetOnto []string
}

func fetchedOrPulled(ctx context.Context, env []string, repo agentRepo, before Start, objects string) (sinceStart, error) {
	log := repo.headLogSince(ctx, before, objects)
	if log.unsaid {
		return sinceStart{}, errors.New("an entry of the HEAD log says nothing of what moved the head")
	}
	since := sinceStart{fetched: append(repo.fetched(ctx), log.pulled...), made: log.made, madeBeforePull: log.madeBeforePull,
		checkedOut: append(slices.Clip(log.movedOnto), log.merges...), merges: log.merges, picked: log.picked, rebased: log.rebased, replayed: log.replayed, timed: log.timed}
	since.resetOnto = namedIn(log.resetOnto, since.fetched)
	fetchHeads := repo.fetchHeadSet()
	for _, onto := range log.movedOnto {
		if name, named := log.mergedFrom[onto]; named && repo.fetchedSource(name, fetchHeads) {
			since.fetched = append(since.fetched, onto)
		}
	}
	// A merge of a local branch took in the agent's own commits, which a fetch names if they were brought.
	merges := slices.DeleteFunc(slices.Clone(log.merges), func(merge string) bool {
		name, named := log.mergedFrom[merge]
		return named && !repo.fetchedSource(name, fetchHeads)
	})
	if len(merges) == 0 {
		return since, nil
	}
	lines, err := commitLines(ctx, env, strings.NewReader(strings.Join(merges, "\n")+"\n"), "rev-list", "--no-walk", "--parents",
		"--ignore-missing", "--stdin")
	if err != nil {
		return sinceStart{}, err
	}
	for _, line := range lines {
		if fields := strings.Fields(line); len(fields) > 2 {
			since.fetched = append(since.fetched, fields[2:]...)
		}
	}
	return since, nil
}

// mostShallowNames is how many commits a shallow file may name: a shallow clone names a few, and git's cost for more grows faster than
// their number.
const mostShallowNames = 1000

// borrowShallow gives the runner's repository the shallow clone's list of commits whose parents it lacks, so git stops there
// instead of failing on a parent it cannot read.
func borrowShallow(dir task.Dir, repo agentRepo) error {
	text, ok := repo.readPlain("shallow", mostRefsFile)
	if !ok {
		return nil
	}
	names := objectNames(text)
	if len(names) > mostShallowNames {
		return fmt.Errorf("the shallow file names %d commits, more than the %d the runner reads", len(names), mostShallowNames)
	}
	return os.WriteFile(filepath.Join(objectsOf(dir), "shallow"), []byte(strings.Join(names, "\n")+"\n"), 0o644)
}

// commit is a commit the head moved onto, with its parents.
type commit struct {
	name    string
	parents []string
}

// broughtCommits is each commit the head moved onto that the turn did not make, newest first: one a ref named when the turn began
// reaches, as an earlier turn's branch merged in; or one a fetch left a name for that was made before the turn began. A commit the
// agent made and pushed is fetched too, so the HEAD logs, which name each commit the agent made, keep it the agent's; a commit the
// agent kept to itself is not fetched, so it stays the agent's as well. A fetch's names and a commit's time are what the agent's repository says, which the
// agent can write; the reader is shown what the whole difference has that this leaves out.
func broughtCommits(ctx context.Context, env []string, before Start, heads []string, since sinceStart) ([]commit, map[string]bool, error) {
	var notBefore []string
	if before.Head != "" {
		notBefore = []string{"^" + before.Head}
	}
	fromStart, err := reachedFrom(ctx, env, before.Refs, notBefore)
	if err != nil {
		return nil, nil, err
	}
	fromFetch, err := reachedFrom(ctx, env, since.fetched, notBefore)
	if err != nil || len(fromStart)+len(fromFetch) == 0 {
		return nil, nil, err
	}
	lines, err := movedOnto(ctx, env, heads, notBefore)
	if err != nil {
		return nil, nil, err
	}
	brought, own := keptBrought(lines, fromStart, fromFetch, since.made)
	return brought, own, nil
}

// keptBrought is each commit of the lines that was brought: one a ref the turn began with reaches, or one a fetch named that the
// agent did not make, as its own commits it pushed and fetched back are; and the name of each commit of the lines that was not.
func keptBrought(lines []string, fromStart, fromFetch, made map[string]bool) ([]commit, map[string]bool) {
	var brought []commit
	own := map[string]bool{}
	for _, line := range lines {
		each, ok := commitIn(line)
		switch {
		case ok && (fromStart[each.name] || fromFetch[each.name] && !made[each.name]):
			brought = append(brought, each)
		case ok:
			own[each.name] = true
		}
	}
	return brought, own
}

// movedOnto is a line of `rev-list --timestamp --parents` for each commit the heads reach that the start did not, newest first.
func movedOnto(ctx context.Context, env []string, heads, notBefore []string) ([]string, error) {
	args := append([]string{"rev-list", mostListed(), "--topo-order", "--parents"}, heads...)
	return commitLines(ctx, env, nil, append(args, notBefore...)...)
}

// reachedFrom is every commit the tips reach that the commits not reach, a missing object passed over.
func reachedFrom(ctx context.Context, env []string, tips, not []string) (map[string]bool, error) {
	if len(tips) == 0 {
		return nil, nil
	}
	input := strings.Join(append(slices.Clip(tips), not...), "\n") + "\n"
	reached, err := gitOut(ctx, env, strings.NewReader(input), "rev-list", mostListed(), "--ignore-missing", "--stdin")
	if err != nil {
		return nil, err
	}
	names := strings.Fields(string(reached))
	if len(names) > mostCommits {
		return nil, fmt.Errorf("a fetch brought more than %d commits", mostCommits)
	}
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set, nil
}

// commitIn reads a line of `rev-list --parents`: the commit, with its parents.
func commitIn(line string) (commit, bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 || objectName(fields[0]) == "" {
		return commit{}, false
	}
	return commit{name: fields[0], parents: fields[1:]}, true
}

// mostListed stops a listing of commits one past the most that are looked at, so a longer one is seen to be.
func mostListed() string { return "--max-count=" + strconv.Itoa(mostCommits+1) }

// newestFirst is the tips with the one the head was first moved onto last first. The head moved onto each commit that a pull checked out in the
// order of the log, not in the order of the commits' dates, which a rewrite made on another machine need not keep; a tip no pull
// checked out is one the head reaches, and is the newest.
func newestFirst(tips, checkedOut []string) []string {
	rank := make(map[string]int, len(checkedOut))
	for at, name := range checkedOut {
		// A rebasing pull moves the head onto the commit it was on again as it starts, so the first time is when it was brought.
		if _, seen := rank[name]; !seen {
			rank[name] = at + 1
		}
	}
	rankOf := func(tip string) int {
		if at, ok := rank[tip]; ok {
			return at
		}
		return len(checkedOut) + 1
	}
	ordered := slices.Clone(tips)
	slices.SortStableFunc(ordered, func(a, b string) int { return rankOf(b) - rankOf(a) })
	return ordered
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

// movedByResetOnly says whether the head ended on a commit only a reset or a checkout moved it onto: no pull, merge or fast-forward
// checked it out.
func movedByResetOnly(head string, since sinceStart) bool {
	return slices.Contains(since.resetOnto, head) && !slices.Contains(since.checkedOut, head)
}
