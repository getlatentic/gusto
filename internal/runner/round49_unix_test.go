//go:build !windows

package runner_test

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// r49 fuzz: upstream adds U- lines, the agent adds A- lines, the start holds S- lines; turn.patch must hold every A- line the end has
// and no U- or S- line.
type r49 struct {
	t      *testing.T
	up     string
	work   string
	clock  int
	nu, na int
	log    []string
}

func (f *r49) git(dir string, args ...string) error {
	f.clock++
	when := fmt.Sprintf("2026-03-%02dT%02d:00:00Z", 1+f.clock/24, f.clock%24)
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=x", "-c", "user.email=x@example.com", "-c", "core.editor=true"}, args...)...)
	c.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+when, "GIT_AUTHOR_DATE="+when, "GIT_EDITOR=true")
	out, err := c.CombinedOutput()
	f.log = append(f.log, fmt.Sprintf("git %s: %v %.80q", strings.Join(args, " "), err, out))
	return err
}

func r49base() string {
	var b strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "base %d\n", i)
	}
	return b.String()
}

// insertAfter puts line after "base k" in file.
func r49insert(path string, k int, line string) {
	data, _ := os.ReadFile(path)
	out := strings.Replace(string(data), "base "+strconv.Itoa(k)+"\n", "base "+strconv.Itoa(k)+"\n"+line+"\n", 1)
	os.WriteFile(path, []byte(out), 0o644)
}

func (f *r49) run(ops []string, dirty, startCommit bool) (fail string) {
	t := f.t
	up, dir := upstreamAndClone(t)
	f.up, f.work = up, dir.WorkingFolder()
	write(t, filepath.Join(up, "s.txt"), r49base())
	f.git(up, "add", "-A")
	f.git(up, "commit", "--quiet", "-m", "s")
	f.git(f.work, "pull", "--quiet", "--ff-only")
	sf := filepath.Join(f.work, "s.txt")
	if startCommit {
		r49insert(sf, 1, "A-start-commit")
		f.git(f.work, "commit", "--quiet", "-am", "early")
	}
	if dirty {
		r49insert(sf, 8, "S-dirty")
		write(t, filepath.Join(f.work, "dirty.txt"), "S-file\n")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	for _, op := range ops {
		f.step(op)
	}
	if err := runner.Diff(dir, before); err != nil {
		return "Diff: " + err.Error()
	}
	own, oerr := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if oerr != nil {
		if os.Getenv("R49FALLBACK") != "" && f.pulled(ops) {
			return "FALLBACK no turn.patch"
		}
		return ""
	}
	patch := string(own)
	for _, l := range strings.Split(patch, "\n") {
		if (strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-")) && !strings.HasPrefix(l, "+++") && !strings.HasPrefix(l, "---") {
			if strings.Contains(l, "U-") || strings.Contains(l, "S-") || strings.HasPrefix(l, "+") && strings.Contains(l, "A-start-commit") {
				return "turn.patch holds line " + l + "\n" + patch
			}
		}
	}
	// A- lines present at end
	end, _ := exec.Command("grep", "-rhoE", "--exclude-dir=.git", "A-[0-9]+", f.work).Output()
	for _, a := range strings.Fields(string(end)) {
		if !strings.Contains(patch, "+"+a+"\n") && !strings.Contains(patch, "+"+a+"\r") {
			st, _ := exec.Command("git", "-C", f.work, "status", "--short").Output()
			lg, _ := exec.Command("git", "-C", f.work, "log", "--oneline", "--all", "--graph").Output()
			return "turn.patch lacks " + a + "\n" + patch + "\nSTATUS\n" + string(st) + string(lg)
		}
	}
	return ""
}

func (f *r49) step(op string) {
	sf := filepath.Join(f.work, "s.txt")
	usf := filepath.Join(f.up, "s.txt")
	switch op {
	case "uc":
		f.nu++
		r49insert(usf, 13+20*(f.nu%15), fmt.Sprintf("U-%d", f.nu))
		f.git(f.up, "commit", "--quiet", "-am", "u")
	case "ucnew":
		f.nu++
		write(f.t, filepath.Join(f.up, fmt.Sprintf("up%d.txt", f.nu)), fmt.Sprintf("U-%d\n", f.nu))
		f.git(f.up, "add", "-A")
		f.git(f.up, "commit", "--quiet", "-m", "u")
	case "urw":
		f.git(f.up, "reset", "--quiet", "--hard", "HEAD~1")
		f.nu++
		r49insert(usf, 13+20*(f.nu%15), fmt.Sprintf("U-%d", f.nu))
		f.git(f.up, "commit", "--quiet", "-am", "u2")
	case "urwold":
		f.clock = max(f.clock-30, 1)
		f.git(f.up, "reset", "--quiet", "--hard", "HEAD~1")
		f.nu++
		r49insert(usf, 13+20*(f.nu%15), fmt.Sprintf("U-%d", f.nu))
		f.git(f.up, "commit", "--quiet", "-am", "u2")
		f.clock += 30
	case "ucopy":
		out, _ := exec.Command("git", "-C", f.work, "show", "HEAD:s.txt").Output()
		for _, l := range strings.Split(string(out), "\n") {
			if n, err := strconv.Atoi(strings.TrimPrefix(l, "A-")); err == nil && strings.HasPrefix(l, "A-") {
				if data, _ := os.ReadFile(usf); !strings.Contains(string(data), l+"\n") {
					r49insert(usf, 3+20*(n%15), l)
				}
			}
		}
		f.git(f.up, "commit", "--quiet", "-am", "copy")
	case "urws":
		f.git(f.up, "reset", "--quiet", "--hard", "HEAD~1")
		f.nu++
		r49insert(usf, 13+20*((f.nu-1)%15), fmt.Sprintf("U-%d", f.nu))
		f.git(f.up, "commit", "--quiet", "-am", "u2")
	case "ae":
		f.na++
		r49insert(sf, 3+20*(f.na%15), fmt.Sprintf("A-%d", f.na))
	case "aenew":
		f.na++
		write(f.t, filepath.Join(f.work, fmt.Sprintf("own%d.txt", f.na)), fmt.Sprintf("A-%d\n", f.na))
	case "ac":
		f.git(f.work, "add", "-A")
		f.git(f.work, "commit", "--quiet", "-m", "a")
	case "aamend":
		f.git(f.work, "add", "-A")
		f.git(f.work, "commit", "--quiet", "--amend", "-m", "a2")
	case "astash":
		f.git(f.work, "stash", "--quiet", "-u")
		f.git(f.work, "stash", "pop", "--quiet")
	case "abranch":
		f.git(f.work, "checkout", "--quiet", "-b", "side"+strconv.Itoa(f.clock))
		f.na++
		r49insert(sf, 3+20*(f.na%15), fmt.Sprintf("A-%d", f.na))
		f.git(f.work, "add", "-A")
		f.git(f.work, "commit", "--quiet", "-m", "side")
		f.git(f.work, "checkout", "--quiet", "-")
		f.git(f.work, "merge", "--quiet", "--no-ff", "--no-edit", "@{-1}")
	case "arevert":
		f.git(f.work, "revert", "--quiet", "--no-edit", "HEAD")
	case "acp":
		f.git(f.work, "checkout", "--quiet", "-b", "cp"+strconv.Itoa(f.clock), "HEAD~1")
		f.git(f.work, "cherry-pick", "--quiet", "main")
		f.git(f.work, "checkout", "--quiet", "-")
	case "pm":
		r49pull(f, "--no-rebase")
	case "pr":
		r49pull(f, "--rebase", "--autostash")
	case "pf":
		f.git(f.work, "pull", "--quiet", "--ff-only")
	case "fm":
		f.git(f.work, "fetch", "--quiet")
		r49abort(f, f.git(f.work, "merge", "--quiet", "--no-edit", "origin/main"))
	case "fr":
		f.git(f.work, "fetch", "--quiet")
		r49abort(f, f.git(f.work, "rebase", "--quiet", "--autostash", "origin/main"))
	}
}

func r49pull(f *r49, args ...string) {
	r49abort(f, f.git(f.work, append([]string{"pull", "--quiet", "--no-edit"}, args...)...))
}

func r49abort(f *r49, err error) {
	if err == nil {
		return
	}
	f.git(f.work, "merge", "--abort")
	f.git(f.work, "rebase", "--abort")
}

var r49ops = []string{"uc", "uc", "ucnew", "urws", "urws", "urws", "ucopy", "ucopy", "pm", "pr", "fm", "fr", "pr", "ae", "ae", "aenew", "ac", "ac", "astash", "abranch", "pm", "pm", "pr", "pf", "fm", "fr"}

func TestR49Fuzz(t *testing.T) {
	seeds := 40
	if s := os.Getenv("R49SEEDS"); s != "" {
		seeds, _ = strconv.Atoi(s)
	}
	first := 0
	if s := os.Getenv("R49FIRST"); s != "" {
		first, _ = strconv.Atoi(s)
	}
	for seed := first; seed < first+seeds; seed++ {
		rng := rand.New(rand.NewSource(int64(seed)))
		var ops []string
		for i := 0; i < 4+rng.Intn(12); i++ {
			ops = append(ops, r49ops[rng.Intn(len(r49ops))])
		}
		dirty, sc := rng.Intn(2) == 0, rng.Intn(2) == 0
		f := &r49{t: t}
		if msg := f.run(ops, dirty, sc); msg != "" {
			// delta-reduce
			for again := true; again; {
				again = false
				for i := range ops {
					try := append(append([]string{}, ops[:i]...), ops[i+1:]...)
					g := &r49{t: t}
					if g.run(try, dirty, sc) != "" {
						ops, again = try, true
						break
					}
				}
			}
			g := &r49{t: t}
			msg = g.run(ops, dirty, sc)
			t.Errorf("seed %d dirty=%v startCommit=%v ops=%v: %s\n%s", seed, dirty, sc, ops, msg, strings.Join(g.log, "\n"))
		}
	}
}

// pulled says whether the ops pull and use only everyday workflows.
func (f *r49) pulled(ops []string) bool {
	pull, up := false, false
	for _, op := range ops {
		switch op {
		case "pm", "pr", "pf", "fm", "fr":
			pull = true
		case "uc", "ucnew":
			up = true
		case "ae", "aenew", "ac", "astash", "abranch":
		default:
			return false
		}
	}
	return pull && up
}

// A pulled commit cherry-picked onto a side branch the agent leaves again is not the turn's change: the working folder ends on the
// pulled commit and the agent wrote nothing.
func TestR49CherryPickOfPulledOntoSideBranch(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up1.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "u")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "checkout", "--quiet", "-b", "cp", "HEAD~1")
	sh(t, work, "cherry-pick", "--quiet", "main")
	sh(t, work, "checkout", "--quiet", "main")
	own, has, whole := done(t, dir, before)
	if has && strings.Contains(own, "U-1") {
		t.Errorf("turn.patch shows the pulled line as the turn's:\n%s\nwhole:\n%s", own, whole)
	}
}

// Control: the same with a plain commit on the side branch instead of a cherry-pick.
func TestR49CherryPickControlPlainCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up1.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "u")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "checkout", "--quiet", "-b", "cp", "HEAD~1")
	write(t, filepath.Join(work, "side.txt"), "side\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "side")
	sh(t, work, "checkout", "--quiet", "main")
	own, has, whole := done(t, dir, before)
	if has && strings.Contains(own, "U-1") {
		t.Errorf("turn.patch shows the pulled line as the turn's:\n%s\nwhole:\n%s", own, whole)
	}
}

// r49cost runs a turn whose start holds dirty tracked files, with `own` own commits that upstream then squash-copied, and gives how
// long Diff took.
func r49cost(t *testing.T, dirty, own int) (took string, has bool) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for i := 0; i < dirty; i++ {
		write0(t, filepath.Join(up, fmt.Sprintf("d/f%d.txt", i)), "base\n")
	}
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "many")
	sh(t, work, "pull", "--quiet", "--ff-only")
	for i := 0; i < dirty; i++ {
		write0(t, filepath.Join(work, fmt.Sprintf("d/f%d.txt", i)), "dirty\n")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	for i := 0; i < own; i++ {
		p := fmt.Sprintf("own%d.txt", i)
		write(t, filepath.Join(work, p), fmt.Sprintf("A-%d\n", i))
		sh(t, work, "add", p)
		sh(t, work, "commit", "--quiet", "-m", p)
		write(t, filepath.Join(up, p), fmt.Sprintf("A-%d\n", i))
	}
	write(t, filepath.Join(up, "U.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "squash")
	sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
	start := time.Now()
	own2, has, _ := done(t, dir, before)
	if has && strings.Contains(own2, "U-1") {
		t.Errorf("turn.patch holds the pulled line")
	}
	return time.Since(start).String(), has
}

func TestR49CostDirtyStart(t *testing.T) {
	for _, n := range []int{200, 600} {
		took, has := r49cost(t, n, 100)
		t.Logf("dirty=%d own=100: Diff %s turn.patch=%v", n, took, has)
	}
}

// A pull --rebase that conflicts on a file upstream deleted and the agent edited, then aborted, and the agent edits again: the turn's
// own change to the file is shown.
func TestR49AbortedRebaseOverUpstreamDelete(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s.txt"), r49base())
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s")
	sh(t, work, "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	r49insert(filepath.Join(work, "s.txt"), 3, "A-1")
	sh(t, work, "commit", "--quiet", "-am", "mine")
	sh(t, up, "rm", "--quiet", "s.txt")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "delete s")
	c := exec.Command("git", "-C", work, "pull", "--rebase", "--no-edit")
	out, err := c.CombinedOutput()
	t.Logf("pull --rebase: %v %s", err, out)
	sh(t, work, "rebase", "--abort")
	r49insert(filepath.Join(work, "s.txt"), 43, "A-2")
	own, has, whole := done(t, dir, before)
	if has && (!strings.Contains(own, "+A-1\n") || !strings.Contains(own, "+A-2\n")) {
		t.Errorf("turn.patch lacks the agent's lines:\n%s\nwhole:\n%s", own, whole)
	}
}

// An upstream deletion of a file that the start holds an uncommitted edit of, and the agent's own commit of it: the pull --rebase
// --autostash conflicts and is aborted, the stash is applied back, and the agent edits the file again. Variants say which parts it needs.
func r49deleteRebase(t *testing.T, early, dirty, autostash bool) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s.txt"), r49base())
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s")
	sh(t, work, "pull", "--quiet", "--ff-only")
	if early {
		r49insert(filepath.Join(work, "s.txt"), 1, "A-start-commit")
		sh(t, work, "commit", "--quiet", "-am", "early")
	}
	if dirty {
		r49insert(filepath.Join(work, "s.txt"), 8, "S-dirty")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, up, "rm", "--quiet", "s.txt")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "delete s")
	args := []string{"-C", work, "pull", "--rebase", "--no-edit"}
	if autostash {
		args = append(args, "--autostash")
	}
	out, err := exec.Command("git", args...).CombinedOutput()
	t.Logf("pull --rebase: %v %.200s", err, out)
	if exec.Command("git", "-C", work, "rebase", "--abort").Run() != nil {
		t.Log("no rebase to abort")
	}
	r49insert(filepath.Join(work, "s.txt"), 43, "A-2")
	own, has, whole := done(t, dir, before)
	if has && !strings.Contains(own, "+A-2\n") {
		t.Errorf("turn.patch lacks the agent's line:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR49AbortedRebaseDeleteEarlyDirtyAutostash(t *testing.T) {
	r49deleteRebase(t, true, true, true)
}
func TestR49AbortedRebaseDeleteEarlyDirty(t *testing.T) { r49deleteRebase(t, true, true, false) }
func TestR49AbortedRebaseDeleteEarly(t *testing.T)      { r49deleteRebase(t, true, false, false) }

// A pull that conflicts with the start's own unpushed commit is aborted, and the agent then edits the file elsewhere: the edit is the
// turn's, and the conflicted pull's lines are not.
func r49contentConflict(t *testing.T, args ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s.txt"), r49base())
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s")
	sh(t, work, "pull", "--quiet", "--ff-only")
	r49insert(filepath.Join(work, "s.txt"), 10, "A-start-commit")
	sh(t, work, "commit", "--quiet", "-am", "early")
	before, err := runner.Snapshot(dir)
	must(t, err)
	r49insert(filepath.Join(up, "s.txt"), 10, "U-1")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-am", "up")
	out, err := exec.Command("git", append([]string{"-C", work, "-c", "user.name=x", "-c", "user.email=x@e.com", "pull", "--no-edit"}, args...)...).CombinedOutput()
	t.Logf("pull %v: %v %.120s", args, err, out)
	exec.Command("git", "-C", work, "rebase", "--abort").Run()
	exec.Command("git", "-C", work, "merge", "--abort").Run()
	r49insert(filepath.Join(work, "s.txt"), 203, "A-2")
	own, has, whole := done(t, dir, before)
	if has && !strings.Contains(own, "+A-2\n") {
		t.Errorf("turn.patch lacks the agent's line:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR49AbortedRebaseContentConflict(t *testing.T) { r49contentConflict(t, "--rebase") }
func TestR49AbortedMergeContentConflict(t *testing.T)  { r49contentConflict(t, "--no-rebase") }

// Upstream rewrites a pulled commit into one that changes other lines; pull --rebase drops the old commit. Nothing the turn wrote is
// removed: the old commit's line goes because upstream no longer has it.
func r49rewriteElsewhere(t *testing.T, ff bool, pull ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "s0.txt"), r47lines(nil))
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "s0")
	sh(t, work, "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{5: "tip one"}))
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-am", "t1")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
	write(t, filepath.Join(up, "s0.txt"), r47lines(map[int]string{25: "tip two"}))
	gitIn(t, up, "2026-03-06T00:00:00Z", "commit", "--quiet", "-am", "t2")
	sh(t, work, append([]string{"pull", "--quiet"}, pull...)...)
	own, has, whole := done(t, dir, before)
	if has && strings.Contains(own, "tip one") {
		t.Errorf("turn.patch shows the dropped pulled line as the turn's:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR49RewriteElsewhereRebase(t *testing.T) { r49rewriteElsewhere(t, true, "--rebase") }

// The agent rebases its own commit onto a pulled commit; upstream then rewrites that commit away, and the agent merges the rewrite.
// The pulled files are the pull's, the agent's file is the turn's.
func r49rebaseThenRewriteThenMerge(t *testing.T, first []string, second ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up1.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "t1")
	write(t, filepath.Join(work, "own.txt"), "A-1\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine")
	sh(t, work, first...)
	sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
	write(t, filepath.Join(up, "up2.txt"), "U-2\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-06T00:00:00Z", "commit", "--quiet", "-m", "t2")
	sh(t, work, second...)
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "U-1") || strings.Contains(own, "U-2") || !strings.Contains(own, "A-1")) {
		t.Errorf("turn.patch is wrong:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR49RebaseThenRewriteThenMerge(t *testing.T) {
	r49rebaseThenRewriteThenMerge(t, []string{"pull", "--quiet", "--rebase"}, "pull", "--quiet", "--no-rebase", "--no-edit")
}
func TestR49RebaseThenRewriteThenRebase(t *testing.T) {
	r49rebaseThenRewriteThenMerge(t, []string{"pull", "--quiet", "--rebase"}, "pull", "--quiet", "--rebase")
}
func TestR49MergeThenRewriteThenRebase(t *testing.T) {
	r49rebaseThenRewriteThenMerge(t, []string{"pull", "--quiet", "--no-rebase", "--no-edit"}, "pull", "--quiet", "--rebase")
}

func TestR49FlagsProbe(t *testing.T) {
	ops := []string{"ucnew", "ac", "fr", "urws", "fm"}
	for _, c := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		f := &r49{t: t}
		t.Logf("dirty=%v startCommit=%v: %q", c[0], c[1], f.run(ops, c[0], c[1]))
	}
}

// The head is moved onto a fetched commit by a rebase (a fast-forward), upstream rewrites that commit away, and the agent merges the
// rewrite after another fetch: the first commit's file is still brought, not written by the turn.
func r49moveRewriteMerge(t *testing.T, move []string, second ...string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up1.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "t1")
	sh(t, work, "fetch", "--quiet")
	sh(t, work, move...)
	sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
	write(t, filepath.Join(up, "up2.txt"), "U-2\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-06T00:00:00Z", "commit", "--quiet", "-m", "t2")
	sh(t, work, "fetch", "--quiet")
	sh(t, work, second...)
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "U-1") || strings.Contains(own, "U-2")) {
		t.Errorf("turn.patch shows pulled lines as the turn's:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR49FetchRebaseRewriteFetchMerge(t *testing.T) {
	r49moveRewriteMerge(t, []string{"rebase", "--quiet", "origin/main"}, "merge", "--quiet", "--no-edit", "origin/main")
}
func TestR49FetchMergeRewriteFetchMerge(t *testing.T) {
	r49moveRewriteMerge(t, []string{"merge", "--quiet", "--no-edit", "origin/main"}, "merge", "--quiet", "--no-edit", "origin/main")
}
func TestR49PullFFRewriteFetchMerge(t *testing.T) {
	r49moveRewriteMerge(t, []string{"merge", "--quiet", "--ff-only", "origin/main"}, "merge", "--quiet", "--no-edit", "origin/main")
}

// Everyday: the agent edits a file the start already holds an uncommitted edit of, commits twice (also a rename and a mode change),
// and pulls an upstream change that copies nothing of the agent's. turn.patch is written.
func TestR49EverydayDirtyStartCommitPull(t *testing.T) {
	for _, pull := range [][]string{{"--no-rebase"}, {"--rebase"}, {"--rebase", "--autostash"}} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		write(t, filepath.Join(up, "s.txt"), r49base())
		write(t, filepath.Join(up, "r.txt"), "rename me\nsecond\nthird\nfourth\nfifth\n")
		write(t, filepath.Join(up, "x.sh"), "echo\n")
		sh(t, up, "add", "-A")
		sh(t, up, "commit", "--quiet", "-m", "s")
		sh(t, work, "pull", "--quiet", "--ff-only")
		r49insert(filepath.Join(work, "s.txt"), 8, "S-dirty")
		before, err := runner.Snapshot(dir)
		must(t, err)
		r49insert(filepath.Join(work, "s.txt"), 83, "A-1")
		sh(t, work, "commit", "--quiet", "-am", "c1")
		sh(t, work, "mv", "r.txt", "renamed.txt")
		sh(t, work, "update-index", "--chmod=+x", "x.sh")
		r49insert(filepath.Join(work, "s.txt"), 203, "A-2")
		sh(t, work, "commit", "--quiet", "-am", "c2")
		r49insert(filepath.Join(up, "s.txt"), 143, "U-1")
		gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-am", "up")
		sh(t, work, append([]string{"pull", "--quiet", "--no-edit"}, pull...)...)
		own, has, whole := done(t, dir, before)
		if !has {
			t.Errorf("%v: no turn.patch\nwhole:\n%s", pull, whole)
			continue
		}
		if strings.Contains(own, "U-1") || strings.Contains(own, "S-dirty") || !strings.Contains(own, "+A-1") || !strings.Contains(own, "+A-2") ||
			!strings.Contains(own, "renamed.txt") {
			t.Errorf("%v: turn.patch wrong:\n%s", pull, own)
		}
	}
}
