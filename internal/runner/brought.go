package runner

import (
	"bytes"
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

// OwnPatch is the turn's own changes, written beside diff.patch when the working folder's repository moved onto commits made
// before the turn began: a pull, a merge or a rebase brought those commits' files, and the turn did not write them. diff.patch
// stays the whole difference, for the record and for shipping.
const OwnPatch = "turn.patch"

// Start is the working folder as a turn found it.
type Start struct {
	// Tree is the working folder as a git tree.
	Tree string
	// Head is the commit the working folder's own repository had checked out, or nothing when it had none.
	Head string
	At   time.Time
}

// head is the commit a working folder's repository has checked out, and where that repository keeps its objects.
type head struct {
	commit  string
	objects string
}

// headOf reads the working folder's repository with a git command that runs no program its configuration names: reading a
// commit name and a path neither stages files nor runs a hook. A folder whose repository has no commit has no head.
func headOf(workingFolder string) head {
	command := exec.Command("git", "-c", "safe.directory=*", "rev-parse", "--path-format=absolute", "--git-common-dir", "HEAD^{commit}")
	command.Dir = workingFolder
	command.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0",
		"GIT_CEILING_DIRECTORIES="+filepath.Dir(workingFolder))
	output, err := command.Output()
	if err != nil {
		return head{}
	}
	lines := strings.Fields(string(output))
	if len(lines) != 2 {
		return head{}
	}
	objects, inside := ownObjects(workingFolder, filepath.Join(lines[0], "objects"))
	if !inside {
		return head{}
	}
	return head{commit: lines[1], objects: objects}
}

// ownObjects is the repository's object directory when it is the working folder's own. The agent writes .git, and on a host
// that runs several people's turns a gitdir file, a link or an alternates file naming another repository would put that
// repository's files in this turn's patch.
func ownObjects(workingFolder, objects string) (string, bool) {
	root, err := filepath.EvalSymlinks(workingFolder)
	if err != nil {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(objects)
	if err != nil || !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
		return "", false
	}
	if _, err := os.Lstat(filepath.Join(resolved, "info", "alternates")); !os.IsNotExist(err) {
		return "", false
	}
	return resolved, true
}

// writeOwnPatch writes OwnPatch when the repository's head moved onto commits made before the turn began. A file those commits
// touched is compared from the version the newest of them left, so a file the turn edited after pulling it shows that edit and
// nothing it pulled. Not being able to tell is not a failed turn: diff.patch still says everything, so it is logged.
func writeOwnPatch(dir task.Dir, before Start, after string) {
	if before.Head == "" {
		return
	}
	now := headOf(dir.WorkingFolder())
	if now.commit == "" || now.commit == before.Head {
		return
	}
	if err := ownPatch(dir, before, after, now); err != nil {
		slog.Warn("what a pull brought into a turn could not be told apart", "task", dir.Path(), "error", err)
	}
}

func ownPatch(dir task.Dir, before Start, after string, now head) error {
	env := append(ownRepository(dir), "GIT_ALTERNATE_OBJECT_DIRECTORIES="+now.objects)
	older, err := madeBefore(env, before, now.commit)
	if err != nil || len(older) == 0 {
		return err
	}
	brought, err := broughtFiles(env, older)
	if err != nil || len(brought) == 0 {
		return err
	}
	base, err := overlay(dir, env, before.Tree, brought)
	if err != nil {
		return err
	}
	return writePatch(dir, OwnPatch, env, base, after)
}

// madeBefore is each commit the head moved onto that was made before the turn began, newest first, as "commit parent", or
// "commit" for a first commit: the line diff-tree reads to compare a commit with its first parent.
func madeBefore(env []string, before Start, now string) ([]string, error) {
	output, err := gitOut(env, nil, "rev-list", "--topo-order", "--timestamp", "--parents", now, "^"+before.Head)
	if err != nil {
		return nil, err
	}
	var older []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		made, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || made >= before.At.Unix() {
			continue
		}
		older = append(older, strings.Join(fields[1:min(len(fields), 3)], " "))
	}
	return older, nil
}

// entry is a file as a tree holds it: its mode and object. A mode of zeros is a file the commit removed.
type entry struct {
	mode, object string
}

// broughtFiles is every file the older commits touched, as the newest of them that touched it left it. diff-tree prints, NUL
// apart, each commit's name and then a ":modes objects status" field and a path for each file it touched.
func broughtFiles(env []string, older []string) (map[string]entry, error) {
	input := strings.Join(older, "\n") + "\n"
	output, err := gitOut(env, strings.NewReader(input), "diff-tree", "--stdin", "-r", "-z", "--root", "--no-renames")
	if err != nil {
		return nil, err
	}
	brought := map[string]entry{}
	tokens := bytes.Split(bytes.TrimSuffix(output, []byte{0}), []byte{0})
	for i := 0; i+1 < len(tokens); i++ {
		fields := strings.Fields(string(tokens[i]))
		if len(fields) < 5 || !strings.HasPrefix(fields[0], ":") {
			continue
		}
		i++
		name := string(tokens[i])
		if _, seen := brought[name]; !seen {
			brought[name] = entry{mode: fields[1], object: fields[3]}
		}
	}
	return brought, nil
}

// overlay is the tree before the turn with each brought file as it was brought, written through an index of the runner's own.
func overlay(dir task.Dir, env []string, tree string, brought map[string]entry) (string, error) {
	env = append(env, "GIT_INDEX_FILE="+filepath.Join(objectsOf(dir), "base-index"))
	if _, err := gitOut(env, nil, "read-tree", tree); err != nil {
		return "", err
	}
	var input strings.Builder
	for name, file := range brought {
		mode := file.mode
		if strings.Trim(mode, "0") == "" {
			// update-index removes a path given mode 0.
			mode = "0"
		}
		fmt.Fprintf(&input, "%s %s\t%s\x00", mode, file.object, name)
	}
	if _, err := gitOut(env, strings.NewReader(input.String()), "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	output, err := gitOut(env, nil, "write-tree")
	return strings.TrimSpace(string(output)), err
}

// gitOut runs git with env and returns what it printed, and what it said on failure.
func gitOut(env []string, input io.Reader, args ...string) ([]byte, error) {
	command := exec.Command("git", args...)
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
