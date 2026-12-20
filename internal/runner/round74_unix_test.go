//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func r74lines() string { return r73lines("S", 26) }

func r74insert(t *testing.T, path, after, line string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), after+"\n") {
		return
	}
	r73write(t, path, strings.Replace(string(data), after+"\n", after+"\n"+line+"\n", 1))
}

// r74step runs one step of a scenario: up1 up2 own1 ownw edit, or a git command.
func r74step(t *testing.T, up, work, step string) {
	t.Helper()
	switch step {
	case "up1":
		r74insert(t, filepath.Join(up, "a.txt"), "Sc", "U1")
		r55Git(up, "", "commit", "--quiet", "-am", "up1")
	case "up2":
		r74insert(t, filepath.Join(up, "a.txt"), "Sq", "U2")
		r73write(t, filepath.Join(up, "n.txt"), "NN1\nNN2\n")
		gitIn(t, up, "", "add", "-A")
		gitIn(t, up, "", "commit", "--quiet", "-m", "up2")
	case "own1":
		r74insert(t, filepath.Join(work, "b.txt"), "Sb", "OWN1")
		r55Git(work, "", "commit", "--quiet", "-am", "own1")
	case "ownw":
		r74insert(t, filepath.Join(work, "b.txt"), "Sb", "OWN1")
	case "edit":
		r74insert(t, filepath.Join(work, "a.txt"), "Sx", "AF1")
	default:
		r55Git(work, "", strings.Fields(step)...)
	}
}

func r74run(t *testing.T, steps []string) (own string, has bool, whole string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r73write(t, filepath.Join(up, "a.txt"), r74lines())
	r73write(t, filepath.Join(up, "b.txt"), r74lines())
	gitIn(t, up, "", "add", "-A")
	gitIn(t, up, "", "commit", "--quiet", "-m", "ab")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	for _, s := range steps {
		r74step(t, up, work, s)
	}
	return done(t, dir, before)
}

var r74scenarios = [][]string{
	{"up1", "up2", "fetch --quiet", "reset --quiet --hard origin/main", "edit"},
	{"up1", "up2", "fetch --quiet", "checkout --quiet -B feat origin/main", "edit"},
	{"up1", "up2", "fetch --quiet", "checkout --quiet --detach origin/main", "edit"},
	{"up1", "up2", "fetch --quiet", "switch --quiet --detach origin/main", "switch --quiet -", "edit"},
	{"up1", "up2", "fetch --quiet", "branch feat origin/main", "checkout --quiet feat", "edit"},
	{"up1", "up2", "fetch --quiet", "reset --quiet --keep origin/main", "edit"},
	{"up1", "up2", "fetch --quiet", "reset --quiet --merge origin/main", "edit"},
	{"up1", "up2", "fetch --quiet", "reset --quiet --soft origin/main", "edit"},
	{"up1", "up2", "fetch --quiet", "reset --quiet --mixed origin/main", "edit"},
	{"up1", "up2", "fetch --quiet", "checkout --quiet origin/main -- a.txt n.txt", "edit"},
	{"own1", "up1", "up2", "fetch --quiet", "reset --quiet --hard origin/main", "edit"},
	{"own1", "up1", "up2", "fetch --quiet", "rebase --quiet origin/main", "edit"},
	{"own1", "up1", "up2", "fetch --quiet", "checkout --quiet -b feat", "reset --quiet --hard origin/main", "cherry-pick main", "edit"},
	{"own1", "up1", "up2", "fetch --quiet", "checkout --quiet -b feat", "merge --quiet --no-edit origin/main", "checkout --quiet main", "checkout --quiet feat", "edit"},
	{"own1", "up1", "up2", "fetch --quiet", "branch feat origin/main", "checkout --quiet feat", "cherry-pick main", "checkout --quiet main", "checkout --quiet feat", "edit"},
	{"own1", "up1", "fetch --quiet", "reset --quiet --hard origin/main", "up2", "fetch --quiet", "reset --quiet --hard HEAD~1", "reset --quiet --hard origin/main", "edit"},
	{"up1", "fetch --quiet", "reset --quiet --hard origin/main", "reset --quiet --hard ORIG_HEAD", "up2", "fetch --quiet", "reset --quiet --soft origin/main", "edit"},
	{"up1", "fetch --quiet", "reset --quiet --hard origin/main", "up2", "fetch --quiet", "reset --quiet --hard origin/main", "reset --quiet --soft HEAD~2", "edit"},
	{"up1", "fetch --quiet", "checkout --quiet --detach origin/main", "up2", "fetch --quiet", "checkout --quiet --detach origin/main", "reset --quiet --mixed HEAD~2", "edit"},
	{"ownw", "up1", "up2", "fetch --quiet", "stash --quiet", "reset --quiet --hard origin/main", "stash pop --quiet", "edit"},
	{"up1", "up2", "fetch --quiet", "checkout --quiet -B feat origin/main", "checkout --quiet main", "edit", "stash --quiet", "checkout --quiet feat", "stash pop --quiet"},
}

func TestReview74Scenarios(t *testing.T) {
	for i, steps := range r74scenarios {
		own, has, _ := r74run(t, steps)
		if !has {
			t.Logf("#%d %v: no turn.patch", i, steps)
			continue
		}
		bad := strings.Contains(own, "+U1") || strings.Contains(own, "+U2") || strings.Contains(own, "+NN") || strings.Contains(own, "-U1") || strings.Contains(own, "-U2") || strings.Contains(own, "-NN")
		if bad || !strings.Contains(own, "\n+AF1\n") {
			t.Errorf("#%d %v:\n%s", i, steps, own)
		}
	}
}

// A reset that moves the head onto a fetched tip and keeps the folder leaves the folder without the fetch's changes. As with
// `merge -s ours` (TestMergeOursInventsNoChanges), the turn did not remove them: turn.patch must not show the turn undoing them,
// in files diff.patch does not have.
func TestReview74SoftOrMixedResetOntoFetchedTipInventsRemovals(t *testing.T) {
	for _, mode := range []string{"--soft", "--mixed"} {
		own, has, whole := r74run(t, []string{"up1", "up2", "fetch --quiet", "reset --quiet " + mode + " origin/main", "edit"})
		if !has {
			continue
		}
		if strings.Contains(own, "n.txt") && !strings.Contains(whole, "n.txt") || strings.Contains(own, "\n-U1\n") || strings.Contains(own, "\n-U2\n") {
			t.Errorf("reset %s origin/main: turn.patch invents the turn removing the fetch's lines:\n%s", mode, own)
		}
	}
}
