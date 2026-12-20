//go:build !windows

package runner_test

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

type scen func(t *testing.T, work, upstream string)

func runScen(t *testing.T, mine bool, f scen) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	f(t, work, upstream)
	own, has, _ := finish(t, dir, before)
	if !has {
		t.Skip("fallback")
	}
	notIn := []string{"pulled.txt", "four from upstream"}
	in := []string{}
	if mine {
		in = []string{"mine.txt"}
	}
	wantTurn(t, own, has, in, notIn)
}

func ownCommit(t *testing.T, work string) {
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
}

func TestFetchMergeOrigin(t *testing.T) {
	runScen(t, true, func(t *testing.T, work, up string) {
		ownCommit(t, work)
		upstreamMoves(t, up)
		gitIn(t, work, "", "fetch", "--quiet")
		gitIn(t, work, "", "merge", "--quiet", "--no-edit", "origin/main")
	})
}
func TestRebaseOrigin(t *testing.T) {
	runScen(t, true, func(t *testing.T, work, up string) {
		ownCommit(t, work)
		upstreamMoves(t, up)
		gitIn(t, work, "", "fetch", "--quiet")
		gitIn(t, work, "", "rebase", "--quiet", "origin/main")
	})
}
func TestDetachedCheckout(t *testing.T) {
	runScen(t, false, func(t *testing.T, work, up string) {
		upstreamMoves(t, up)
		gitIn(t, work, "", "fetch", "--quiet")
		gitIn(t, work, "", "checkout", "--quiet", "--detach", "origin/main")
	})
}
func TestTwoPulls(t *testing.T) {
	runScen(t, true, func(t *testing.T, work, up string) {
		upstreamMoves(t, up)
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
		ownCommit(t, work)
		write(t, filepath.Join(up, "p2.txt"), "p2\n")
		gitIn(t, up, "", "add", "-A")
		gitIn(t, up, "", "commit", "--quiet", "-m", "p2")
		gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	})
}
func TestPullExplicit(t *testing.T) {
	runScen(t, true, func(t *testing.T, work, up string) {
		ownCommit(t, work)
		upstreamMoves(t, up)
		gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit", "origin", "main")
	})
}
func TestPullRebaseAutostash(t *testing.T) {
	runScen(t, true, func(t *testing.T, work, up string) {
		ownCommit(t, work)
		upstreamMoves(t, up)
		write(t, filepath.Join(work, "dirty.txt"), "x\n")
		gitIn(t, work, "", "add", "dirty.txt")
		gitIn(t, work, "", "pull", "--quiet", "--rebase", "--autostash")
	})
}
func TestResetHardOrigin(t *testing.T) {
	runScen(t, false, func(t *testing.T, work, up string) {
		upstreamMoves(t, up)
		gitIn(t, work, "", "fetch", "--quiet")
		gitIn(t, work, "", "reset", "--quiet", "--hard", "origin/main")
	})
}
func TestMergeFFOnly(t *testing.T) {
	runScen(t, false, func(t *testing.T, work, up string) {
		upstreamMoves(t, up)
		gitIn(t, work, "", "fetch", "--quiet")
		gitIn(t, work, "", "merge", "--quiet", "--ff-only", "origin/main")
	})
}
func TestPullThenAmend(t *testing.T) {
	runScen(t, true, func(t *testing.T, work, up string) {
		ownCommit(t, work)
		upstreamMoves(t, up)
		gitIn(t, work, "", "pull", "--quiet", "--rebase")
		write(t, filepath.Join(work, "mine.txt"), "mine2\n")
		gitIn(t, work, "", "commit", "--quiet", "-a", "--amend", "--no-edit")
	})
}
func TestPullThenRevert(t *testing.T) {
	runScen(t, true, func(t *testing.T, work, up string) {
		ownCommit(t, work)
		upstreamMoves(t, up)
		gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
		gitIn(t, work, "", "reset", "--quiet", "--soft", "HEAD~1")
		gitIn(t, work, "", "commit", "--quiet", "-m", "squashed")
	})
}

// forgedIndex is a version 2 git index holding one entry per path.
func forgedIndex(paths []string) []byte {
	var b []byte
	b = append(b, "DIRC"...)
	b = binary.BigEndian.AppendUint32(b, 2)
	b = binary.BigEndian.AppendUint32(b, uint32(len(paths)))
	for _, p := range paths {
		entry := make([]byte, 62)
		binary.BigEndian.PutUint32(entry[24:28], 0o100644)
		binary.BigEndian.PutUint16(entry[60:62], uint16(min(len(p), 0xfff)))
		entry = append(entry, p...)
		entry = append(entry, 0)
		for len(entry)%8 != 0 {
			entry = append(entry, 0)
		}
		b = append(b, entry...)
	}
	return append(b, make([]byte, 20)...)
}

// The agent's index names many paths, none of them in folders that exist; the runner holds each distinct folder prefix of each
// of them in a map, so its memory grows with the folders named, not with the index.
func TestIndexOfDeepMissingPathsBloatsMemory(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	const entries, depth = 3000, 2000
	var paths []string
	for i := 0; i < entries; i++ {
		paths = append(paths, fmt.Sprintf("p%05d/", i)+strings.Repeat("a/", depth-2)+"f")
	}
	index := forgedIndex(paths)
	must(t, os.WriteFile(filepath.Join(work, ".git", "index"), index, 0o644))
	var peak atomic.Uint64
	stop := make(chan struct{})
	go func() {
		var m runtime.MemStats
		for {
			select {
			case <-stop:
				return
			default:
			}
			runtime.ReadMemStats(&m)
			if m.HeapAlloc > peak.Load() {
				peak.Store(m.HeapAlloc)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	must(t, runner.Diff(dir, before))
	close(stop)
	grown := int64(peak.Load()) - int64(base.HeapAlloc)
	t.Logf("index is %d bytes; the runner's heap grew by %d bytes", len(index), grown)
	if grown > 4*int64(len(index))+64<<20 {
		t.Errorf("a %d-byte index made the runner hold %d bytes", len(index), grown)
	}
}

func deepChain(t *testing.T, top string, depth int) {
	t.Helper()
	must(t, os.MkdirAll(top, 0o755))
	home, err := os.Getwd()
	must(t, err)
	defer os.Chdir(home)
	must(t, os.Chdir(top))
	for i := 0; i < depth; i++ {
		must(t, os.Mkdir("a", 0o755))
		must(t, os.Chdir("a"))
	}
}

func deepRepoTimes(t *testing.T, where string, depth int, andDiff bool) (time.Duration, time.Duration) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	made := time.Now()
	deepChain(t, filepath.Join(work, ".git", where), depth)
	fmt.Fprintln(os.Stderr, "made", where, depth, time.Since(made))
	start := time.Now()
	before, err := runner.Snapshot(dir)
	must(t, err)
	snap := time.Since(start)
	fmt.Fprintln(os.Stderr, "snapshot", snap)
	if !andDiff {
		return snap, 0
	}
	start = time.Now()
	must(t, runner.Diff(dir, before))
	return snap, time.Since(start)
}

// A chain of folders in the agent's .git/logs/refs/heads is listed one folder at a time, each opened from the top through the root,
// with no depth limit and no look at the deadline, so Snapshot's time grows with the square of the chain's depth.
func TestDeepBranchLogFoldersStallSnapshot(t *testing.T) {
	snap, _ := deepRepoTimes(t, "logs/refs/heads", 500, false)
	t.Logf("a chain of 500 folders: Snapshot took %v", snap)
	if snap > 3*time.Second {
		t.Errorf("Snapshot took %v with a chain of 500 folders in .git/logs/refs/heads; 5000 pass the 10-minute deadline, which this loop never checks", snap)
	}
}

func TestDeepRefFoldersStallSnapshot(t *testing.T) {
	snap, diff := deepRepoTimes(t, "refs/heads", 500, true)
	t.Logf("a chain of 500 folders: Snapshot took %v, Diff %v", snap, diff)
	if snap+diff > 6*time.Second {
		t.Errorf("Snapshot and Diff took %v with a chain of 500 folders in .git/refs/heads", snap+diff)
	}
}
