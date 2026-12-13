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
	// pulled is each of movedOnto a pull moved onto, which it fetched; a merge's fast-forward fetched nothing, so what it moved
	// onto is brought only when a ref the turn began with or a fetch names it, not when the agent made it in a worktree since gone.
	pulled []string
	// picked is the subject of each commit a cherry-pick made.
	picked []string
	// made is each commit the agent made here: committed, picked, reverted or replayed by a rebase. What a fetch names and the
	// agent did not make was brought, whenever it was made, as a commit somebody pushed during the turn.
	made map[string]bool
}

// headLogSince reads the entries of the HEAD logs written since the turn began: what each plain log holds past the length it had
// then, as the start marked it. A log the start did not mark is read by the time of its entries, which the box's clock wrote and
// so may differ from the runner's: all of it when it is new, as the start marked every log, else from the turn's start. A
// repository that keeps its refs in a reftable keeps the log there too; it is listed borrowing the object directory objects, and
// read by time.
func (a agentRepo) headLogSince(ctx context.Context, before Start, objects string) headLog {
	log := headLog{made: map[string]bool{}}
	if _, err := a.root.Lstat(filepath.FromSlash("logs/HEAD")); err != nil {
		if text, ok := a.reftableLog(ctx, objects); ok {
			log.read(text, before.At)
		}
	}
	// Together, the logs are read up to mostRefsFile bytes, one at a time.
	left := int64(mostRefsFile)
	logs, _ := a.plainLogs()
	for _, name := range logs {
		if text, ok := a.readPlain(name, left); ok {
			left -= int64(len(text))
			log.readSince(text, before.Logs, name, before.At)
		}
	}
	return log
}

// logsCut says whether the HEAD log is shorter than it was when the turn began, or gone, as expiring the reflog leaves it. A
// repository that keeps its refs in a reftable keeps no plain HEAD log to measure.
func (a agentRepo) logsCut(ctx context.Context, marks LogMarks) bool {
	length, marked := marks.Lengths["logs/HEAD"]
	if _, table := a.reftable(ctx); table || !marked {
		return false
	}
	info, err := a.root.Lstat(filepath.FromSlash("logs/HEAD"))
	return err != nil || info.Size() < length
}

// LogMarks is how long each of the agent's plain HEAD and branch logs was when a turn began, by its path in the repository. Every
// says every log was marked, none passed over for the caps.
type LogMarks struct {
	Lengths map[string]int64
	Every   bool
}

// logMarks is how long each of the repository's plain logs is now.
func (a agentRepo) logMarks() LogMarks {
	logs, every := a.plainLogs()
	marks := LogMarks{Lengths: map[string]int64{}, Every: every}
	for _, name := range logs {
		if info, err := a.root.Lstat(filepath.FromSlash(name)); err == nil && info.Mode().IsRegular() {
			marks.Lengths[name] = info.Size()
		}
	}
	return marks
}

// plainLogs is the repository's HEAD log, each linked worktree's, and each branch's, and whether that is every one there is.
func (a agentRepo) plainLogs() ([]string, bool) {
	logs := []string{"logs/HEAD"}
	worktrees := a.worktrees()
	for _, name := range worktrees {
		logs = append(logs, path.Join("worktrees", name, "logs", "HEAD"))
	}
	branches := a.branchLogs()
	return append(logs, branches...), len(worktrees) < mostWorktrees && len(branches) < mostBranchLogs
}

// readSince adds what the entries of a log written since the turn began say: those past the length the marks give it, when the
// log has grown from it; all of them when the log is new; else those whose time is at or after at.
func (log *headLog) readSince(text []byte, marks LogMarks, name string, at time.Time) {
	length, marked := marks.Lengths[name]
	switch {
	case marked && length <= int64(len(text)) && (length == 0 || text[length-1] == '\n'):
		log.read(text[length:], time.Time{})
	case !marked && marks.Every && marks.Lengths != nil:
		log.read(text, time.Time{})
	default:
		log.read(text, at)
	}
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
			log.noteMade(commit, message)
		case pulling(message) && (strings.Contains(message, "Fast-forward") || strings.Contains(message, "(start): checkout")):
			log.movedOnto = append(log.movedOnto, commit)
			if strings.HasPrefix(message, "pull") {
				log.pulled = append(log.pulled, commit)
			}
		}
	}
}

// noteMade notes a commit the agent made, and what its message says it was: a pick, or a merge the agent committed itself, after a
// pull stopped at a conflict or with --no-commit, which took in its other parents as a merge that committed at once did.
func (log *headLog) noteMade(commit, message string) {
	log.made[commit] = true
	if subject, found := strings.CutPrefix(message, "cherry-pick: "); found {
		log.picked = append(log.picked, strings.Clone(subject))
	}
	if strings.Contains(message, "Merge made") || strings.HasPrefix(message, "commit (merge)") {
		log.merges = append(log.merges, commit)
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
