package runner

import (
	"context"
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
	if !ok {
		return log
	}
	for _, line := range strings.Split(string(text), "\n") {
		commit, message := logEntry(line, at)
		switch {
		case commit == "":
		case madeByAgent(message):
			log.made[commit] = true
			if strings.Contains(message, "Merge made") {
				log.merges = append(log.merges, commit)
			}
		case pulling(message) && (strings.Contains(message, "Fast-forward") || strings.Contains(message, "(start): checkout")):
			log.movedOnto = append(log.movedOnto, commit)
		}
	}
	return log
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
