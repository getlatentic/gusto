package runner

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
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
	// moved is how many times each of movedOnto is in it, so a commit is found in it at once.
	moved map[string]int
	// resetOnto is each commit a reset or a checkout moved the head onto: a fetched one is brought, though the head may be moved off
	// it again with the files kept.
	resetOnto []string
	// pulled is each of movedOnto a pull moved onto, which it fetched; a merge's fast-forward fetched nothing, so what it moved
	// onto is brought only when a ref the turn began with or a fetch names it, not when the agent made it in a worktree since gone.
	pulled []string
	// picked is the subject of each commit a cherry-pick made.
	picked []string
	// made is each commit the agent made here: committed, picked, reverted or replayed by a rebase. What a fetch names and the
	// agent did not make was brought, whenever it was made, as a commit somebody pushed during the turn.
	made map[string]bool
	// mergedFrom is, for each commit a merge moved onto or made, what the merge was told to take in: a branch's name, or the
	// commit's own name for FETCH_HEAD.
	mergedFrom map[string]string
	// madeBeforePull is each commit the agent made, in a log, before a later entry of that log moved the head onto what a pull
	// brought or made a merge: work the pull may have brought a copy of, as an upstream that squash-merged the agent's pushed branch
	// does.
	madeBeforePull []string
	// unsaid is whether an entry says nothing of what moved the head, as one `git update-ref` writes with no message: whether the
	// commit it moved onto was made or fetched is then not told.
	unsaid bool
	// startedMoved and startedPulled are how long movedOnto and pulled were when the last rebase began: a rebase that is aborted
	// returns the head to where it was, so what its start moved onto was not brought.
	startedMoved, startedPulled int
	// rebased is where each rebase began in movedOnto, and the commit it moved the head onto.
	rebased []rebaseStart
	// madeSince is each commit the agent made in the log being read since the head last moved onto something else.
	madeSince []string
	// replayed is each commit a rebase or a cherry-pick made by replaying one.
	replayed map[string]bool
	// timed is the commits the agent made, the newest mostMadeNoted of them, each with when, in seconds, by the clock that wrote the log.
	timed []madeCommit
}

// headLogSince reads the entries of the HEAD logs written since the turn began: what each plain log holds past the length it had
// then, as the start marked it. A log the start did not mark is read by the time of its entries, which the box's clock wrote and
// so may differ from the runner's: all of it when it is new, as the start marked every log, else from the turn's start. A
// repository that keeps its refs in a reftable keeps the log there too; it is listed borrowing the object directory objects, and
// read by time.
func (a agentRepo) headLogSince(ctx context.Context, before Start, objects string) headLog {
	log := headLog{made: map[string]bool{}, replayed: map[string]bool{}, mergedFrom: map[string]string{}}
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
			if name != "logs/HEAD" {
				log.takeMadeOf(headLog{made: map[string]bool{}, replayed: map[string]bool{}, mergedFrom: map[string]string{}}, text, before, name)
				continue
			}
			log.readSince(text, before.Logs, name, before.At)
		}
	}
	return log
}

// takeMadeOf adds what a log other than the repository's own HEAD log says the agent made: a linked worktree's, or a branch's, which
// outlives the worktree it was made in. What a pull there brought moved that head and not the repository's, so it is brought into
// the repository only where a merge in the repository's own log takes it in.
func (log *headLog) takeMadeOf(own headLog, text []byte, before Start, name string) {
	own.readSince(text, before.Logs, name, before.At)
	// A commit the agent already made by committing is its own, whatever pick or replay makes the same commit again.
	for commit := range own.replayed {
		if !log.made[commit] {
			log.replayed[commit] = true
		}
	}
	for commit := range own.made {
		log.made[commit] = true
	}
	log.timed = append(log.timed, own.timed...)
}

// plainLogs is the repository's HEAD log, each linked worktree's, and each branch's, and whether that is every one there is.
func (a agentRepo) plainLogs() ([]string, bool) {
	logs := []string{"logs/HEAD"}
	worktrees := a.worktrees()
	for _, name := range worktrees {
		logs = append(logs, path.Join("worktrees", name, "logs", "HEAD"))
	}
	branches, wholeBranches := a.branchLogs()
	return append(logs, branches...), len(worktrees) < mostWorktrees && wholeBranches
}

// readSince adds what the entries of a log written since the turn began say: those past the entry the marks say ended it, wherever
// that is now; all of them when the log is new; else those whose time is at or after at.
func (log *headLog) readSince(text []byte, marks LogMarks, name string, at time.Time) {
	_, marked := marks.Lengths[name]
	end, found := marks.endIn(text, name)
	switch {
	case found:
		log.read(text[end:], time.Time{})
	case !marked && marks.Every && marks.Lengths != nil:
		log.read(text, time.Time{})
	default:
		log.read(text, at)
	}
}

// mostBranchLogs is how many branches' logs the runner reads, mostBranchLogFolders how many folders of them it lists, and
// mostRefDepth how many folders deep a ref's name may go: git's own names are a few folders deep, and a deeper chain costs each
// look at it the length of the chain.
const (
	mostBranchLogs       = 256
	mostBranchLogFolders = 1024
	mostRefDepth         = 64
)

// branchLogs is the log of each of the repository's branches, as logs/refs/heads/ keeps them: git logs a commit in its branch's
// log in whichever worktree it was made, and that log outlives the worktree.
// It says too whether that is every log there is: not when a folder held more entries than were listed, or the caps stopped the walk.
func (a agentRepo) branchLogs() ([]string, bool) {
	walk := branchWalk{folders: []string{"logs/refs/heads"}, whole: true}
	for listed := 0; len(walk.folders) > 0 && len(walk.logs) < mostBranchLogs && listed < mostBranchLogFolders; listed++ {
		walk.list(a)
	}
	return walk.logs, walk.whole && len(walk.folders) == 0 && len(walk.logs) < mostBranchLogs
}

// branchWalk is a walk of the branch logs' folders, the folders still to list taken last first, and whether it has left any out.
type branchWalk struct {
	logs    []string
	folders []string
	whole   bool
}

// list adds the logs and folders in the last folder to list.
func (w *branchWalk) list(a agentRepo) {
	folder := w.folders[len(w.folders)-1]
	w.folders = w.folders[:len(w.folders)-1]
	entries := a.listFolder(folder, mostBranchLogs)
	w.whole = w.whole && len(entries) < mostBranchLogs
	for _, entry := range entries {
		name := path.Join(folder, entry.Name())
		switch {
		case entry.IsDir() && strings.Count(name, "/") < mostRefDepth:
			w.folders = append(w.folders, name)
		case entry.IsDir():
			w.whole = false
		case entry.Type().IsRegular() && len(w.logs) < mostBranchLogs:
			w.logs = append(w.logs, name)
		}
	}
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

// noteUnsaid notes a line that is an entry with no message.
func (log *headLog) noteUnsaid(line []byte, at time.Time) {
	if len(line) > mostLogLine || bytes.IndexByte(line, '\t') >= 0 || movesNothing(line) {
		return
	}
	// With a tab added it reads as an entry with no message.
	if commit, _ := lineEntry(append(line[:len(line):len(line)], '\t'), at); commit != "" {
		log.unsaid = true
	}
}

// movesNothing says whether a log line moves from no commit or onto the one it moves from: the line git writes when a branch is made
// for a new worktree, or when HEAD is pointed at another branch of the same commit. It moved no head onto anything brought.
func movesNothing(line []byte) bool {
	first, rest, _ := bytes.Cut(line, []byte(" "))
	second, _, _ := bytes.Cut(rest, []byte(" "))
	return len(first) > 0 && (len(bytes.Trim(first, "0")) == 0 || bytes.Equal(first, second))
}

// mostLogLine is the longest line of a log that is read: git's own are a few hundred bytes, and a longer one is no entry.
const mostLogLine = 64 << 10

// lineEntry is logEntry of a line, unless it is too long to be one.
func lineEntry(line []byte, at time.Time) (commit, message string) {
	if len(line) > mostLogLine {
		return "", ""
	}
	return logEntry(string(line), at)
}

// read adds what the entries of a HEAD log written at or after at say. It keeps a copy of each commit it notes, not the text.
func (log *headLog) read(text []byte, at time.Time) {
	log.madeSince = nil
	for len(text) > 0 {
		var line []byte
		line, text, _ = bytes.Cut(text, []byte("\n"))
		commit, message := lineEntry(line, at)
		log.noteUnsaid(line, at)
		if commit = strings.Clone(commit); commit != "" {
			if madeByAgent(message) {
				log.noteTimed(commit, entryTime(line))
			}
			log.entry(commit, message)
		}
	}
}

// entry notes one entry of a log: a commit the head was moved onto, and the message that says what moved it.
func (log *headLog) entry(commit, message string) {
	switch {
	case madeByAgent(message):
		// A merge a pull made holds what it brought, so it is no work of the agent's before a pull.
		if pulling(message) {
			log.settleMade()
		} else {
			log.madeSince = append(log.madeSince, commit)
		}
		log.noteMade(commit, message)
	case movedHead(message):
		log.settleMade()
		log.noteMovedOnto(commit, message)
	case strings.HasPrefix(message, "rebase") && strings.Contains(message, "(abort)"):
		log.undoRebase()
		log.settleMade()
	case strings.HasPrefix(message, "checkout: moving from") && log.moved[commit] > 0:
		// Going back to a commit a pull moved the head onto takes nothing from before that pull to after it: what the agent made on
		// another branch since stays where it was made.
	case message == "reset: moving to HEAD":
		// A reset to where the head is, as a stash does, moves nothing.
	default:
		// Any other move of the head, as a reset or a rebase onto what a fetch brought, takes the work made so far to before it.
		log.noteOtherMove(commit, message)
	}
}

// noteOtherMove notes a move of the head that is no pull, as a reset or a checkout of a commit: the work made so far is before it, and
// the commit it moved onto is noted for the fetched ones to be told.
func (log *headLog) noteOtherMove(commit, message string) {
	log.settleMade()
	if strings.HasPrefix(message, "reset: moving to ") || strings.HasPrefix(message, "checkout: moving from") {
		log.resetOnto = append(log.resetOnto, strings.Clone(commit))
	}
}

// movedHead says whether a message is of a fast-forward, or of the start of a pull's rebase or of any rebase: the head moved onto what
// was brought.
func movedHead(message string) bool {
	started := strings.Contains(message, "(start): checkout")
	return pulling(message) && (strings.Contains(message, "Fast-forward") || started) || strings.HasPrefix(message, "rebase") && started
}

// settleMade takes the work made so far to before a move of the head.
func (log *headLog) settleMade() {
	log.madeBeforePull, log.madeSince = append(log.madeBeforePull, log.madeSince...), nil
}

// noteMovedOnto notes a commit a fast-forward or the start of a rebase moved the head onto, and what it was told to take in.
func (log *headLog) noteMovedOnto(commit, message string) {
	if strings.Contains(message, "(start): checkout") {
		log.startedMoved, log.startedPulled = len(log.movedOnto), len(log.pulled)
		log.rebased = append(log.rebased, rebaseStart{at: len(log.movedOnto), commit: commit})
	}
	log.movedOnto = append(log.movedOnto, commit)
	if log.moved == nil {
		log.moved = map[string]int{}
	}
	log.moved[commit]++
	log.noteMergedFrom(commit, message)
	if strings.HasPrefix(message, "pull") {
		log.pulled = append(log.pulled, commit)
	}
}

// undoRebase forgets what an aborted rebase's start moved the head onto: the abort returns the head to where it was.
func (log *headLog) undoRebase() {
	for _, commit := range log.movedOnto[min(log.startedMoved, len(log.movedOnto)):] {
		log.moved[commit]--
	}
	log.movedOnto, log.pulled = log.movedOnto[:min(log.startedMoved, len(log.movedOnto))], log.pulled[:min(log.startedPulled, len(log.pulled))]
	log.rebased = slices.DeleteFunc(log.rebased, func(each rebaseStart) bool { return each.at >= log.startedMoved })
}

// noteMade notes a commit the agent made, and what its message says it was: a pick, or a merge the agent committed itself, after a
// pull stopped at a conflict or with --no-commit, which took in its other parents as a merge that committed at once did.
func (log *headLog) noteMade(commit, message string) {
	// A commit the agent made by committing, and a pick or a replay made again with the same name, is the agent's own work.
	again := log.made[commit]
	log.made[commit] = true
	if !again && (strings.HasPrefix(message, "rebase") || strings.HasPrefix(message, "cherry-pick")) {
		log.replayed[commit] = true
	}
	if subject, found := strings.CutPrefix(message, "cherry-pick: "); found {
		log.picked = append(log.picked, strings.Clone(subject))
	}
	if strings.Contains(message, "Merge made") || strings.HasPrefix(message, "commit (merge)") {
		log.merges = append(log.merges, commit)
		log.noteMergedFrom(commit, message)
	}
}

// noteMergedFrom notes what a "merge <name>: …" entry took in, as git logs a merge: the name it was given.
func (log *headLog) noteMergedFrom(commit, message string) {
	if rest, found := strings.CutPrefix(message, "merge "); found {
		if name, _, found := strings.Cut(rest, ": "); found {
			log.mergedFrom[commit] = strings.Clone(name)
		}
	}
	if name, found := strings.CutPrefix(message, "rebase (start): checkout "); found {
		log.mergedFrom[commit] = strings.Clone(name)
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

// entryTime is when a line of a log says it was written, in seconds, or nothing.
func entryTime(line []byte) int64 {
	entry, _, _ := bytes.Cut(line, []byte("\t"))
	fields := strings.Fields(string(entry))
	if len(fields) < 4 {
		return 0
	}
	when, _ := strconv.ParseInt(fields[len(fields)-2], 10, 64)
	return when
}

// logEntry is the commit a line of the HEAD log moved onto and its message, when it was written at or after at.
func logEntry(line string, at time.Time) (commit, message string) {
	entry, message, found := strings.Cut(line, "\t")
	if !found {
		return "", ""
	}
	fields := strings.Fields(entry)
	if len(fields) < 4 || objectName(fields[1]) == "" {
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
	return pulling(message) && (strings.Contains(message, "Merge made") || underPullAction(message))
}

// underPullAction says whether a commit's message carries a pull's action name, as the agent's own commit does when it sets
// GIT_REFLOG_ACTION: git adds the commit's subject after a fast-forward's words only for a commit made, never for a pull's move.
func underPullAction(message string) bool {
	return strings.Contains(message, "Fast-forward: ") && !strings.HasSuffix(message, "Fast-forward")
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
	return objectNames(text)
}

// squashHeads is each commit a squash merge not yet committed is taking in: git writes them to SQUASH_MSG, and no MERGE_HEAD.
func (a agentRepo) squashHeads() []string {
	text, ok := a.readPlain("SQUASH_MSG", mostRefsFile)
	if !ok {
		return nil
	}
	return squashedCommits(text)
}

// squashedPreface is how git begins the message of a squash merge, which lists each commit it took in.
const squashedPreface = "Squashed commit of the following:"

// squashedCommits is each commit a squash merge's message lists, as git writes it: a line "commit" and the commit's name.
func squashedCommits(message []byte) []string {
	if !bytes.HasPrefix(bytes.TrimSpace(message), []byte(squashedPreface)) {
		return nil
	}
	var commits []string
	eachLine(message, func(line []byte) {
		if name, found := bytes.CutPrefix(line, []byte("commit ")); found {
			if object := objectName(string(bytes.TrimSpace(name))); object != "" {
				commits = append(commits, object)
			}
		}
	})
	return commits
}

// madeCommit is a commit the agent made and when.
type madeCommit struct {
	commit string
	at     int64
}

// mostMadeNoted is how many of the agent's commits are kept with their time.
const mostMadeNoted = 256

func (log *headLog) noteTimed(commit string, at int64) {
	if len(log.timed) >= mostMadeNoted {
		log.timed = append(log.timed[:0], log.timed[1:]...)
	}
	log.timed = append(log.timed, madeCommit{commit, at})
}
