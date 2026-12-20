//go:build !windows

package runner

import (
	"context"
	"github.com/getlatentic/gusto/internal/integration"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/harness"
	"github.com/getlatentic/gusto/pkg/task"
)

// The lines of a harness's output wait for the record in a queue of 256 lines, and a line may be 4 MiB: a harness that prints long
// lines faster than the record takes them holds up to a gigabyte of the runner's memory in that queue.
func TestReview85AQueueOfLongLinesWaitingForTheRecordHoldsBoundedMemory(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	recorder, err := Open(dir, harness.Adapter{Stream: harness.Plain})
	if err != nil {
		t.Fatal(err)
	}
	// The record's raw log is a pipe that is read slowly, as a slow disk or a network volume is.
	slowRead, slowWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	recorder.raw.Close()
	recorder.raw = slowWrite
	go func() {
		buf := make([]byte, 1<<20)
		for {
			if _, err := slowRead.Read(buf); err != nil {
				return
			}
			time.Sleep(4 * time.Millisecond)
		}
	}()
	var peak atomic.Uint64
	stop := make(chan struct{})
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		var stats runtime.MemStats
		for {
			select {
			case <-stop:
				return
			case <-time.After(30 * time.Millisecond):
				runtime.GC()
				runtime.ReadMemStats(&stats)
				if stats.HeapAlloc > peak.Load() {
					peak.Store(stats.HeapAlloc)
				}
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const lines, size = 14, 4000000
	command := exec.CommandContext(ctx, "sh", "-c",
		`i=0; while [ $i -lt 40 ]; do head -c 4000000 /dev/zero | tr '\0' a; echo; i=$((i+1)); done`)
	ownGroup(command)
	if _, err := stream(ctx, command, recorder); err != nil {
		t.Fatal(err)
	}
	close(stop)
	<-sampled
	slowWrite.Close()
	slowRead.Close()
	recorder.transcript.Close()
	if held := peak.Load(); held > 40<<20 {
		t.Errorf("the runner held %d MiB live while a harness printed %d lines of %d MB to a record that was slow: the queue of lines is bounded by their number and not their size", held>>20, lines, size/1_000_000)
	}
	_ = io.Discard
}

// A person's kept home belongs to the agent, which may leave a file where the image keeps a folder of settings. The next task's
// settings are copied over what is there, whatever it is: a file in the way is replaced and does not fail every later task.
func TestReview85AFileWhereTheImageKeepsAFolderDoesNotFailTheNextTask(t *testing.T) {
	settings := t.TempDir()
	r85must(t, os.MkdirAll(filepath.Join(settings, "opencode"), 0o755))
	r85must(t, os.WriteFile(filepath.Join(settings, "opencode", "config.json"), []byte("{}"), 0o644))
	was := harnessSettings
	harnessSettings = settings
	defer func() { harnessSettings = was }()
	home := t.TempDir()
	t.Setenv("HOME", home)
	r85must(t, os.MkdirAll(filepath.Join(home, ".config"), 0o755))
	r85must(t, os.WriteFile(filepath.Join(home, ".config", "opencode"), []byte("in the way"), 0o644))
	kept := agent{keptHome: true}
	if err := kept.freshenHome(); err != nil {
		t.Fatalf("a file where the image keeps a folder fails the task's start: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "opencode", "config.json")); err != nil {
		t.Errorf("the image's settings were not given: %v", err)
	}
}

func r85must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func r85plugin(t *testing.T, version string, skillFiles map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	manifest := `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"demo","version":"` + version + `"}`
	r85must(t, os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644))
	skill := filepath.Join(dir, "skills", "demo")
	r85must(t, os.MkdirAll(skill, 0o755))
	front := "---\nname: demo\ndescription: does a thing\n---\nbody\n"
	r85must(t, os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte(front), 0o644))
	for name, text := range skillFiles {
		r85must(t, os.WriteFile(filepath.Join(skill, name), []byte(text), 0o644))
	}
	return dir
}

// A version's fingerprint of a skill is how two versions are told apart skill by skill. Two skills whose files differ, here one
// holding in a its text and the whole of b, have different fingerprints.
func TestReview85TwoSkillsWithDifferentFilesHaveDifferentFingerprints(t *testing.T) {
	store, err := integration.Open(t.TempDir())
	r85must(t, err)
	_, first, err := store.Import(r85plugin(t, "1", map[string]string{"a": "X", "b": "Y"}), integration.Source{Kind: "folder"}, "admin")
	r85must(t, err)
	held, second, err := store.Import(r85plugin(t, "2", map[string]string{"a": "X\x00b\x00Y"}), integration.Source{Kind: "folder"}, "admin")
	r85must(t, err)
	if first.ID == second.ID {
		t.Fatalf("two different versions are one version %s", first.ID)
	}
	changes, err := held.Compare(first.ID, second.ID)
	r85must(t, err)
	if len(changes.SkillsChanged) == 0 {
		t.Errorf("the skill's file b was dropped and a's text changed, and the comparison for the person deciding says no skill changed: %+v", changes)
	}
}

// A line of an agent's output past the limit is cut and the lines after it are still read, as stream does: the agent's turn is not the
// agent's failure for one long line, such as a tool result holding a large file. Over the protocol, the conversation ends with a
// failed turn, and the agent is held on a pipe nobody reads until it is killed.
func TestReview85AnOverlongLineOnTheProtocolDoesNotFailTheTurn(t *testing.T) {
	dir := task.Dir(t.TempDir())
	r85must(t, dir.Make())
	adapter, err := harness.Load("", "dsh")
	r85must(t, err)
	record, err := Open(dir, adapter)
	r85must(t, err)
	defer record.Close()
	script := `while IFS= read -r line; do
  id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
  case "$line" in
    *'"initialize"'*) echo '{"jsonrpc":"2.0","id":'"$id"',"result":{"protocolVersion":1,"agentCapabilities":{},"authMethods":[]}}' ;;
    *'"session/new"'*) echo '{"jsonrpc":"2.0","id":'"$id"',"result":{"sessionId":"s1"}}' ;;
    *'"session/prompt"'*) head -c 17000000 /dev/zero | tr '\0' a; echo; echo '{"jsonrpc":"2.0","id":'"$id"',"result":{"stopReason":"end_turn"}}'; exit 0 ;;
  esac
done`
	command := exec.Command("sh", "-c", script)
	started := time.Now()
	exit, err := converse(context.Background(), command, t.TempDir(), task.Spec{Brief: "go"}, nil, "", record)
	if err != nil {
		t.Fatal(err)
	}
	if exit != 0 {
		stderr, _ := os.ReadFile(dir.OutFile("stderr.log"))
		t.Errorf("a turn the agent answered exited %d after %v because of one long line: %s", exit, time.Since(started), stderr)
	}
}
