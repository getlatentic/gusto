package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/getlatentic/gusto/internal/repoaccess"
	"github.com/getlatentic/gusto/pkg/task"
)

// Fill puts the repository in workspace/, or makes an empty one when no
// repository is named. The clone happens here, outside the box, so a credential
// for the repository never goes in with the agent. A directory that already holds a checkout is left alone,
// so a run can be repeated against the same tree.
func Fill(spec task.Spec, dir task.Dir) error {
	// A turn in a conversation works in the conversation's directory, which is
	// mounted over this one. Cloning here would write files nobody reads.
	if spec.Session != "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir.WorkingFolder(), ".git")); err == nil {
		return nil
	}
	if spec.Repo == "" {
		// Not every task starts from a repository. The working folder is one anyway,
		// because a run says what it changed by diffing it.
		return git(dir.WorkingFolder(), "init", "--quiet", ".")
	}
	forge, err := repoaccess.FromEnv()
	if err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(context.Background(), CloneDeadline)
	defer stop()
	if err := forge.Clone(ctx, spec.Repo, dir.Path(), "workspace"); err != nil {
		// A repository the App does not reach is a refusal, said in the
		// record like any other, and not a run that failed somewhere.
		if errors.As(err, &repoaccess.NotInstalledError{}) {
			return Refuse(dir, err)
		}
		return err
	}
	if err := repoaccess.AcceptableRef(spec.Ref); err != nil {
		return Refuse(dir, err)
	}
	return git(dir.WorkingFolder(), "checkout", "--quiet", spec.Ref)
}

// CloneDeadline bounds the whole clone of a task's repository, whatever the transport: a remote can hold a connection open
// before it has said anything, which no transfer speed limit sees.
var CloneDeadline = 30 * time.Minute

// Snapshot is the working folder as a git tree, before the agent touches it, with the commit its own repository is on. A
// turn in a conversation works in a folder earlier turns already changed, and what this turn changed is the difference from
// here, not from the folder's first commit.
//
// The trees are made in a repository of the runner's own, with the working folder as
// its working tree. A workspace's own .git is the agent's to write, and git runs
// the programs its configuration names (a filter, an fsmonitor) when it stages
// files; the runner is root, so staging with the agent's configuration would
// hand the agent root in the box during the one step that writes the record.
func Snapshot(dir task.Dir) (Start, error) {
	start, err := takeSnapshot(dir)
	if err != nil {
		// A snapshot that failed has no Diff to remove the runner's repository it staged files into.
		_ = os.RemoveAll(objectsOf(dir))
	}
	return start, err
}

func takeSnapshot(dir task.Dir) (Start, error) {
	at := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), gitDeadline)
	defer cancel()
	// A snapshot starts the runner's repository afresh, so nothing a run that failed before its Diff left is taken up.
	if err := makeRunnerTemp(); err != nil {
		return Start{}, err
	}
	if err := os.RemoveAll(objectsOf(dir)); err != nil {
		return Start{}, err
	}
	start := repoStart(ctx, dir.WorkingFolder(), at)
	head := start.Head
	tree, scan, err := treeOf(ctx, dir, head, nil)
	var top unreadableTop
	if errors.As(err, &top) {
		slog.Warn("the working folder cannot be staged, so the turn's changes will not be recorded", "task", dir.Path(), "err", err)
		start.Unrecorded = top.name
		return start, nil
	}
	if err != nil {
		return Start{}, err
	}
	files, err := indexEntries(dir)
	if err != nil {
		return Start{}, err
	}
	left := append(slices.Clip(scan.unreadable), scan.unstageable...)
	start.Tree, start.Files, start.LeftOut = tree, files, left[:min(len(left), mostStartLeftOut)]
	return start, nil
}

// Diff writes what the agent changed since before: every file added,
// removed or edited, new ones with their contents.
func Diff(dir task.Dir, before Start) error {
	defer os.RemoveAll(objectsOf(dir))
	ctx, cancel := context.WithTimeout(context.Background(), gitDeadline)
	defer cancel()
	if before.Unrecorded != "" {
		return writeUnrecorded(dir, before.Unrecorded)
	}
	if done, err := diffWithoutFolder(ctx, dir, before); done {
		return err
	}
	after, scan, err := treeOf(ctx, dir, before.Head, before.LeftOut)
	var top unreadableTop
	if errors.As(err, &top) {
		slog.Warn("the working folder cannot be staged, so the turn's changes are not recorded", "task", dir.Path(), "err", err)
		return writeUnrecorded(dir, top.name)
	}
	if err != nil {
		return err
	}
	// Only the runner writes the turn's own patch; one already in out/ is not the runner's.
	if err := dir.RemoveOut(OwnPatch); err != nil {
		return err
	}
	if err := writeUnstaged(dir, scan); err != nil {
		return err
	}
	if err := writeWholePatch(ctx, dir, ownObjects(dir), before, after); err != nil {
		return err
	}
	whole, err := os.Stat(dir.OutFile("diff.patch"))
	if err != nil {
		return err
	}
	// Telling the turn's changes apart reads the folder's ignore files, which git would wait on in a folder left out.
	if len(scan.unreadable) == 0 {
		writeOwnPatch(dir, before, after, whole.Size(), scan)
	}
	return nil
}

// objectsOf is where a task's trees are kept while it runs, outside the task directory and the working folder, so neither the
// agent nor the record holds it, and inside the runner's own temp folder, so nobody else can make it first.
func objectsOf(dir task.Dir) string {
	path, err := filepath.Abs(dir.Path())
	if err != nil {
		path = dir.Path()
	}
	sum := sha256.Sum256([]byte(path))
	return filepath.Join(runnerTemp(), "trees-"+hex.EncodeToString(sum[:8]))
}

// runnerTemps is the runner's own folder chosen in each temp folder, so a turn's snapshot and diff, run by one process, use one.
var runnerTemps = struct {
	sync.Mutex
	chosen map[string]string
}{chosen: map[string]string{}}

// runnerTemp is the runner's own folder in the shared temp folder: the one chosen, or, before one is, gusto-runner-<uid>.
func runnerTemp() string {
	runnerTemps.Lock()
	defer runnerTemps.Unlock()
	if chosen, found := runnerTemps.chosen[os.TempDir()]; found {
		return chosen
	}
	return stableRunnerTemp()
}

func stableRunnerTemp() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("gusto-runner-%d", os.Getuid()))
}

var errTempNotOwn = errors.New("the runner's temp folder is not its own: another user made it, or can write in it")

// makeRunnerTemp chooses the runner's temp folder, readable by nobody else: gusto-runner-<uid> when the runner made it, a folder
// not a link that it owns and nobody else may enter. A repository another user planted there would run what its configuration
// names, so when somebody else made that name first, a folder of a name nobody can foresee is made instead and logged.
func makeRunnerTemp() error {
	runnerTemps.Lock()
	defer runnerTemps.Unlock()
	if _, found := runnerTemps.chosen[os.TempDir()]; found {
		return nil
	}
	folder := stableRunnerTemp()
	err := checkRunnerTemp(folder)
	if errors.Is(err, errTempNotOwn) {
		slog.Warn("somebody else made the runner's temp folder; the runner uses one of its own", "folder", folder)
		folder, err = os.MkdirTemp(os.TempDir(), filepath.Base(folder)+"-*")
	}
	if err != nil {
		return err
	}
	runnerTemps.chosen[os.TempDir()] = folder
	return nil
}

// checkRunnerTemp makes the folder, or checks the one there is a folder, not a link, that the runner owns and nobody else may enter.
func checkRunnerTemp(folder string) error {
	if err := os.Mkdir(folder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := os.Lstat(folder)
	if err != nil {
		return err
	}
	if !info.IsDir() || !privateToRunner(info) {
		return errTempNotOwn
	}
	return nil
}

// ownRepository is the environment that makes git use the runner's repository
// and the task's working folder, and nothing else's configuration: no system or user
// file, and no prompt.
func ownRepository(dir task.Dir) []string {
	return withVars(ownObjects(dir), "GIT_WORK_TREE="+workingFolderOf(dir))
}

// ownObjects is the runner's repository with no working tree, for commands that read only trees and commits. With a working tree,
// git opens a nested repository of the working folder when it merges a change to it, and reads that repository's configuration,
// which is the agent's.
func ownObjects(dir task.Dir) []string {
	return withVars(os.Environ(), append(noConfig(),
		"GIT_DIR="+objectsOf(dir),
		"GIT_INDEX_FILE="+filepath.Join(objectsOf(dir), "index"),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_NO_LAZY_FETCH=1",
	)...)
}

// noConfig keeps git from reading any configuration but the repository's: no system or user file, and not the ignore and
// attributes files git reads from the home by default, which is the agent's, where a FIFO would hold git and a pattern would
// hide the agent's files from the record.
func noConfig() []string {
	return []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=core.excludesFile", "GIT_CONFIG_VALUE_0=" + os.DevNull,
		"GIT_CONFIG_KEY_1=core.attributesFile", "GIT_CONFIG_VALUE_1=" + os.DevNull}
}

func workingFolderOf(dir task.Dir) string {
	workingFolder, err := filepath.Abs(dir.WorkingFolder())
	if err != nil {
		return dir.WorkingFolder()
	}
	return workingFolder
}

// makeOwnRepository makes the runner's own repository for a task, in the hash the agent's uses, unless it is made, and is how many
// hex digits name an object in it. The agent's hash is its head's, or, when it has no commit yet, the one its configuration names.
func makeOwnRepository(ctx context.Context, dir task.Dir, head string) (int, error) {
	if err := makeRunnerTemp(); err != nil {
		return 0, err
	}
	if _, err := os.Stat(filepath.Join(objectsOf(dir), "HEAD")); err == nil {
		format, err := gitLine(ctx, ownObjects(dir), "rev-parse", "--show-object-format")
		return formatLen(format), err
	}
	format := "sha1"
	if len(head) == 64 || (head == "" && agentConfig(ctx, dir, "extensions.objectformat") == "sha256") {
		format = "sha256"
	}
	// No configuration and no template: the home is the agent's, and a template's configuration would become the runner's.
	_, err := gitOut(ctx, withVars(os.Environ(), noConfig()...), nil, "init", "--quiet", "--bare", "--template=",
		"--object-format="+format, objectsOf(dir))
	return formatLen(format), err
}

// formatLen is how many hex digits name an object in a hash git names: SHA-256's 64, else SHA-1's 40.
func formatLen(format string) int {
	if format == "sha256" {
		return 64
	}
	return 40
}

// treeOf writes the working tree, ignored files left out but those the agent tracks, as a tree object. The runner's repository
// names objects as the working folder's repository, on head, does, so the two can be read together. scan is what was found in the
// folder before git was let in.
func treeOf(ctx context.Context, dir task.Dir, head string, alsoLeftOut []string) (tree string, scan folderScan, err error) {
	objectLen, err := makeOwnRepository(ctx, dir, head)
	if err != nil {
		return "", folderScan{}, err
	}
	shareExclude(dir)
	env := withLineEndings(ctx, dir, ownRepository(dir))
	staged, err := readStaged(ctx, dir, env)
	if err != nil {
		return "", folderScan{}, err
	}
	scan, err = scanFolder(ctx, workingFolderOf(dir), staged.folders)
	if err != nil {
		return "", folderScan{}, err
	}
	if err := collapseLeftOut(dir, &scan, alsoLeftOut); err != nil {
		return "", folderScan{}, err
	}
	nested, err := nestedRepos(ctx, dir, env, scan, staged.gitlinks)
	if err != nil {
		return "", folderScan{}, err
	}
	if err := stageFolder(ctx, dir, env, objectLen/2, nested, &scan); err != nil {
		return "", folderScan{}, err
	}
	if err := stageNested(ctx, dir, env, nested, objectLen); err != nil {
		return "", folderScan{}, err
	}
	tree, err = gitLine(ctx, env, "write-tree")
	return tree, scan, err
}

func git(at string, args ...string) error {
	return gitWith(at, "", args...)
}

// gitWith runs git with one more variable in its environment.
func gitWith(at, variable string, args ...string) error {
	command := exec.Command("git", args...)
	command.Dir = at
	if variable != "" {
		command.Env = append(os.Environ(), variable)
	}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, output)
	}
	return nil
}

// collapseLeftOut adds the paths to what the scan leaves out, gives a folder in place of many of them, and logs what is left out.
// So many at the top of the folder that they cannot be given by a folder leave nothing of it to stage.
func collapseLeftOut(dir task.Dir, scan *folderScan, also []string) error {
	var unreadableFits, unstageableFits bool
	scan.unreadable, unreadableFits = collapsed(scan.unreadable, mostLeftOutPaths)
	scan.unstageable, unstageableFits = collapsed(withoutRepeats(append(scan.unstageable, also...)), mostLeftOutPaths)
	switch {
	case !unreadableFits:
		return unreadableTop{name: scan.unreadable[0]}
	case !unstageableFits:
		return unreadableTop{name: scan.unstageable[0]}
	}
	if len(scan.unreadable) > 0 {
		slog.Warn("folders git would wait on are left out of the snapshot", "task", dir.Path(), "count", len(scan.unreadable),
			"first", scan.unreadable[0])
	}
	if len(scan.unstageable) > 0 {
		slog.Warn("paths git cannot stage, or not in time, are left out of the snapshot", "task", dir.Path(),
			"count", len(scan.unstageable), "first", scan.unstageable[0])
	}
	return nil
}
