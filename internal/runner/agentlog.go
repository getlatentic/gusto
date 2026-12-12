package runner

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// pulledSince is what the repository's HEAD log says pulls and merges since the time brought in: the commit a fast-forward, or the
// start of a rebasing pull, moved onto; and each merge commit a pull or merge made, whose parents after the first are what it took
// in. A fetch writes FETCH_HEAD afresh, so a pull is read here too, or a second pull would hide the first. Like every sign of what
// was brought, it is what the agent's repository says.
// A repository that keeps its refs in a reftable keeps the log there too; it is listed borrowing the object directory objects.
func (a agentRepo) pulledSince(ctx context.Context, at time.Time, objects string) (movedOnto, merges []string) {
	text, ok := a.readPlain("logs/HEAD", mostRefsFile)
	if !ok {
		text, ok = a.reftableLog(ctx, objects)
	}
	if !ok {
		return nil, nil
	}
	for _, line := range strings.Split(string(text), "\n") {
		commit, message := pullEntry(line, at)
		switch {
		case commit == "":
		case strings.Contains(message, "Merge made"):
			merges = append(merges, commit)
		case strings.Contains(message, "Fast-forward"), strings.Contains(message, "(start): checkout"):
			movedOnto = append(movedOnto, commit)
		}
	}
	return movedOnto, merges
}

// pullEntry is the commit a line of the HEAD log moved onto and its message, when a pull or merge wrote it at or after at.
func pullEntry(line string, at time.Time) (commit, message string) {
	entry, message, found := strings.Cut(line, "\t")
	fields := strings.Fields(entry)
	if !found || len(fields) < 4 || objectName(fields[1]) == "" || !pulling(message) {
		return "", ""
	}
	if when, err := strconv.ParseInt(fields[len(fields)-2], 10, 64); err != nil || when < at.Unix() {
		return "", ""
	}
	return fields[1], message
}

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
