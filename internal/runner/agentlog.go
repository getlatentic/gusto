package runner

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// headLog is what the repository's HEAD log says since a time. Like every sign of what was brought, it is what the agent's
// repository says.
type headLog struct {
	// movedOnto is each commit a fast-forward, or the start of a rebasing pull, moved onto; merges each merge commit a pull or merge
	// made, whose parents after the first are what it took in. A fetch writes FETCH_HEAD afresh, so a pull is read here too, or a
	// second pull would hide the first.
	movedOnto, merges []string
	// made is each commit the agent made here: committed, picked, reverted or replayed by a rebase. What a fetch names and the
	// agent did not make was brought, whenever it was made, as a commit somebody pushed during the turn.
	made map[string]bool
}

// headLogSince reads the HEAD log's entries written at or after at. A repository that keeps its refs in a reftable keeps the log
// there too; it is listed borrowing the object directory objects.
func (a agentRepo) headLogSince(ctx context.Context, at time.Time, objects string) headLog {
	log := headLog{made: map[string]bool{}}
	text, ok := a.readPlain("logs/HEAD", mostRefsFile)
	if !ok {
		text, ok = a.reftableLog(ctx, objects)
	}
	if ok {
		log.read(text, at)
	}
	var logs []string
	for _, name := range a.worktrees() {
		logs = append(logs, path.Join("worktrees", name, "logs", "HEAD"))
	}
	// Together, the logs of the worktrees and the branches are read up to mostRefsFile bytes, one at a time.
	left := int64(mostRefsFile)
	for _, name := range append(logs, a.branchLogs()...) {
		if text, ok := a.readPlain(name, left); ok {
			left -= int64(len(text))
			log.read(text, at)
		}
	}
	return log
}

// mostBranchLogs is how many branches' logs the runner reads.
const mostBranchLogs = 256

// branchLogs is the log of each of the repository's branches, as logs/refs/heads/ keeps them: git logs a commit in its branch's
// log in whichever worktree it was made, and that log outlives the worktree.
func (a agentRepo) branchLogs() []string {
	var logs []string
	folders := []string{"logs/refs/heads"}
	for len(folders) > 0 && len(logs) < mostBranchLogs {
		folder := folders[0]
		folders = folders[1:]
		for _, entry := range a.listFolder(folder, mostBranchLogs) {
			name := path.Join(folder, entry.Name())
			if entry.IsDir() {
				folders = append(folders, name)
			} else if entry.Type().IsRegular() && len(logs) < mostBranchLogs {
				logs = append(logs, name)
			}
		}
	}
	return logs
}

// listFolder is at most most entries of a folder of the repository's, or none when it is not a folder.
func (a agentRepo) listFolder(name string, most int) []fs.DirEntry {
	folder, err := a.root.OpenFile(filepath.FromSlash(name), os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil
	}
	defer folder.Close()
	entries, _ := folder.ReadDir(most)
	return entries
}

// read adds what the entries of a HEAD log written at or after at say. It keeps a copy of each commit it notes, not the text.
func (log *headLog) read(text []byte, at time.Time) {
	for len(text) > 0 {
		var line []byte
		line, text, _ = bytes.Cut(text, []byte("\n"))
		commit, message := logEntry(string(line), at)
		commit = strings.Clone(commit)
		switch {
		case commit == "":
		case madeByAgent(message):
			log.made[commit] = true
			// A merge the agent committed itself, after a pull stopped at a conflict or with --no-commit, took in its other
			// parents as a merge that committed at once did.
			if strings.Contains(message, "Merge made") || strings.HasPrefix(message, "commit (merge)") {
				log.merges = append(log.merges, commit)
			}
		case pulling(message) && (strings.Contains(message, "Fast-forward") || strings.Contains(message, "(start): checkout")):
			log.movedOnto = append(log.movedOnto, commit)
		}
	}
}

// mostWorktrees is how many of the repository's linked worktrees the runner reads the HEAD logs of.
const mostWorktrees = 64

// worktrees is the name of each of the repository's linked worktrees, as git keeps them under worktrees/: work the agent
// committed in one with no branch is logged there, not in the repository's own HEAD log.
func (a agentRepo) worktrees() []string {
	var names []string
	for _, entry := range a.listFolder("worktrees", mostWorktrees) {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// logEntry is the commit a line of the HEAD log moved onto and its message, when it was written at or after at.
func logEntry(line string, at time.Time) (commit, message string) {
	entry, message, found := strings.Cut(line, "\t")
	fields := strings.Fields(entry)
	if !found || len(fields) < 4 || objectName(fields[1]) == "" {
		return "", ""
	}
	if when, err := strconv.ParseInt(fields[len(fields)-2], 10, 64); err != nil || when < at.Unix() {
		return "", ""
	}
	return fields[1], message
}

// madeByAgent says whether a HEAD log entry's message is of a command that made the commit it moved onto: a commit, a merge
// commit, a pick, a revert, or a step of a rebase that replays a commit. A rebase's start and finish only move onto a commit.
func madeByAgent(message string) bool {
	for _, command := range []string{"commit", "cherry-pick", "revert", "am"} {
		if strings.HasPrefix(message, command+":") || strings.HasPrefix(message, command+" (") {
			return true
		}
	}
	if strings.Contains(message, "rebase") {
		for _, step := range rebaseReplays {
			if strings.Contains(message, step) {
				return true
			}
		}
	}
	return pulling(message) && strings.Contains(message, "Merge made")
}

// rebaseReplays is how a rebase names, in the HEAD log, each step that writes a commit.
var rebaseReplays = []string{"(pick)", "(reword)", "(edit)", "(squash)", "(fixup)", "(continue)"}

func pulling(message string) bool {
	return strings.HasPrefix(message, "pull") || strings.HasPrefix(message, "merge")
}

// mergeHeads is each commit a merge not yet committed is taking in, as a pull left with a conflict, or with --no-commit.
func (a agentRepo) mergeHeads() []string {
	text, ok := a.readPlain("MERGE_HEAD", mostRefsFile)
	if !ok {
		return nil
	}
	var heads []string
	for _, line := range strings.Fields(string(text)) {
		if objectName(line) != "" {
			heads = append(heads, line)
		}
	}
	return heads
}

// squashHeads is each commit a squash merge not yet committed is taking in: git writes them to SQUASH_MSG, and no MERGE_HEAD.
func (a agentRepo) squashHeads() []string {
	text, ok := a.readPlain("SQUASH_MSG", mostRefsFile)
	if !ok {
		return nil
	}
	return squashedCommits(string(text))
}

// squashedPreface is how git begins the message of a squash merge, which lists each commit it took in.
const squashedPreface = "Squashed commit of the following:"

// squashedCommits is each commit a squash merge's message lists, as git writes it: a line "commit" and the commit's name.
func squashedCommits(message string) []string {
	if !strings.HasPrefix(strings.TrimSpace(message), squashedPreface) {
		return nil
	}
	var commits []string
	for _, line := range strings.Split(message, "\n") {
		if name, found := strings.CutPrefix(line, "commit "); found && objectName(strings.TrimSpace(name)) != "" {
			commits = append(commits, strings.TrimSpace(name))
		}
	}
	return commits
}
