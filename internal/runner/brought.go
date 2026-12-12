package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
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

// gitDeadline is how long one git command may take. The working folder is the agent's, and nothing it holds may keep a turn from
// ending.
const gitDeadline = 10 * time.Minute

// headOf is the commit the working folder's repository has checked out, read without running git in it.
func headOf(workingFolder string) string {
	repo, ok := openAgentRepo(workingFolder)
	if !ok {
		return ""
	}
	return repo.head()
}

// writeOwnPatch writes OwnPatch when the repository's head moved onto commits brought from elsewhere. Not being able to tell is not
// a failed turn: diff.patch still says everything, so it is logged.
func writeOwnPatch(dir task.Dir, before Start, after string) {
	if before.Head == "" {
		return
	}
	repo, ok := openAgentRepo(dir.WorkingFolder())
	if !ok {
		return
	}
	now := repo.head()
	if now == "" || now == before.Head {
		return
	}
	if err := ownPatch(dir, repo, before, now, after); err != nil {
		slog.Warn("what a pull brought into a turn could not be told apart", "task", dir.Path(), "error", err)
	}
}

func ownPatch(dir task.Dir, repo agentRepo, before Start, now, after string) error {
	objects, own := repo.objects()
	if !own {
		return errors.New("the repository's objects are not all its own")
	}
	if err := borrowShallow(dir, repo); err != nil {
		return err
	}
	env := append(ownRepository(dir), "GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects)
	brought, err := broughtCommits(env, before, now, repo.fetched())
	if err != nil || len(brought) == 0 {
		return err
	}
	base, err := startWithBrought(env, before, brought)
	if err != nil {
		return err
	}
	if base, err = withoutIgnored(dir, env, base, after); err != nil {
		return err
	}
	return writePatch(dir, OwnPatch, env, base, after)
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
// to itself is not fetched, so it stays the agent's as well.
func broughtCommits(env []string, before Start, now string, fetched []string) ([]commit, error) {
	if len(fetched) == 0 {
		return nil, nil
	}
	reached, err := gitOut(env, strings.NewReader(strings.Join(fetched, "\n")+"\n^"+before.Head+"\n"), "rev-list", "--stdin")
	if err != nil {
		return nil, err
	}
	fromFetch := map[string]bool{}
	for _, name := range strings.Fields(string(reached)) {
		fromFetch[name] = true
	}
	output, err := gitOut(env, nil, "rev-list", "--topo-order", "--timestamp", "--parents", now, "^"+before.Head)
	if err != nil {
		return nil, err
	}
	var brought []commit
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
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

// startWithBrought is the working folder as the turn found it with what was brought merged in, three ways, as git merges: an
// earlier turn's edit stays, and so does a file the turn did not touch. A merge that conflicts is not guessed at.
func startWithBrought(env []string, before Start, brought []commit) (string, error) {
	env = append(env, "GIT_AUTHOR_NAME=gusto", "GIT_AUTHOR_EMAIL=runner@gusto.invalid", "GIT_COMMITTER_NAME=gusto",
		"GIT_COMMITTER_EMAIL=runner@gusto.invalid", "GIT_AUTHOR_DATE=@0 +0000", "GIT_COMMITTER_DATE=@0 +0000")
	start, err := gitLine(env, "commit-tree", before.Tree, "-p", before.Head, "-m", "start")
	if err != nil {
		return "", err
	}
	tree := before.Tree
	for _, tip := range tipsOf(brought) {
		if tree, err = gitLine(env, "merge-tree", "--write-tree", "--no-messages", start, tip); err != nil {
			return "", fmt.Errorf("merging in %s: %w", tip, err)
		}
		if start, err = gitLine(env, "commit-tree", tree, "-p", start, "-p", tip, "-m", "brought"); err != nil {
			return "", err
		}
	}
	return tree, nil
}

// withoutIgnored takes out of the base each file it has that the end of the turn lacks because the working folder ignores it: the
// runner's trees leave ignored files out, so a file a pull brought into an ignored folder would read as one the turn deleted.
func withoutIgnored(dir task.Dir, env []string, base, after string) (string, error) {
	gone, err := gitOut(env, nil, "diff", "--name-only", "-z", "--no-renames", "--diff-filter=D", base, after)
	if err != nil || len(gone) == 0 {
		return base, err
	}
	ignored, err := gitOut(env, bytes.NewReader(gone), "-C", dir.WorkingFolder(), "check-ignore", "--no-index", "-z", "--stdin")
	if err != nil || len(ignored) == 0 {
		// check-ignore says it found nothing by failing with no output.
		return base, nil
	}
	env = append(env, "GIT_INDEX_FILE="+filepath.Join(objectsOf(dir), "base-index"))
	if _, err := gitOut(env, nil, "read-tree", base); err != nil {
		return "", err
	}
	if _, err := gitOut(env, bytes.NewReader(ignored), "update-index", "-z", "--force-remove", "--stdin"); err != nil {
		return "", err
	}
	return gitLine(env, "write-tree")
}

// gitOut runs git with env, for at most gitDeadline, and returns what it printed, and what it said on failure.
func gitOut(env []string, input io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitDeadline)
	defer cancel()
	command := exec.CommandContext(ctx, "git", args...)
	command.Env = env
	command.Stdin = input
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return output, nil
}

// gitLine is the first line git printed.
func gitLine(env []string, args ...string) (string, error) {
	output, err := gitOut(env, nil, args...)
	line, _, _ := strings.Cut(string(output), "\n")
	return strings.TrimSpace(line), err
}
