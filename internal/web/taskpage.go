package web

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/record"
	"github.com/getlatentic/gusto/pkg/spend"
	"github.com/getlatentic/gusto/pkg/task"
)

// ran is one thing the harness did, as out/commands.jsonl keeps it.
type ran struct {
	Tool   string          `json:"tool"`
	Title  string          `json:"title"`
	Status string          `json:"status"`
	Input  json.RawMessage `json:"input"`
	// At is how much of the transcript had been written when it ran, which puts it among the words around it. A run from before it was kept has none.
	At *int64 `json:"at,omitempty"`
}

// Says is the line a person reads for it: the harness's own title when it
// gave one, and otherwise what it was asked to do.
func (r ran) Says() string {
	if r.Title != "" {
		return r.Title
	}
	var command struct {
		Command string `json:"command"`
		Path    string `json:"file_path"`
	}
	if json.Unmarshal(r.Input, &command) == nil {
		if command.Command != "" {
			return command.Command
		}
		if command.Path != "" {
			return command.Path
		}
	}
	var plain string
	if json.Unmarshal(r.Input, &plain) == nil {
		return plain
	}
	return string(r.Input)
}

// ranBy reads what a run did: its last 200 steps, since the newest are what a person watching it needs. It is bounded, because a
// harness that loops can write thousands, and the file itself is one link away.
func ranBy(dir task.Dir) []ran {
	last, _ := ranByCounted(dir)
	return last
}

// ranByCounted is ranBy and how many steps the run took in all.
func ranByCounted(dir task.Dir) ([]ran, int) {
	file, err := dir.OpenOut("commands.jsonl")
	if err != nil {
		return nil, 0
	}
	defer file.Close()
	const most = 200
	var done []ran
	total := 0
	eachLongLine(file, mostStepLine, func(line []byte, tooLong bool) {
		var one ran
		if tooLong {
			total++
			return
		}
		if json.Unmarshal(line, &one) != nil {
			return
		}
		total++
		// The oldest are dropped in a batch, so the cost of keeping the last most steps is spread over the steps read.
		if len(done) == 2*most {
			done = append(done[:0], done[most:]...)
		}
		done = append(done, one)
	})
	return done[max(len(done)-most, 0):], total
}

// mostStepLine is the longest line of the record of commands that is read; a longer one is counted as a step and not shown.
const mostStepLine = 4 << 20

// eachLongLine gives each line of a reader to take, and says of a line longer than most that it was too long, with none of its
// text. A line that is too long does not stop the lines after it from being read.
func eachLongLine(in io.Reader, most int, take func(line []byte, tooLong bool)) {
	reader := bufio.NewReaderSize(in, 64*1024)
	var line []byte
	tooLong := false
	for {
		part, more, err := reader.ReadLine()
		if err != nil {
			return
		}
		if !tooLong {
			line = append(line, part...)
			tooLong = len(line) > most
		}
		if more {
			if tooLong {
				line = nil
			}
			continue
		}
		take(line, tooLong)
		line, tooLong = line[:0], false
	}
}

// calls is a run's traffic through the proxy: the model calls it made, what
// they came to, and the other hosts it tried to reach.
type calls struct {
	Tally  spend.Tally
	Model  []spend.Call
	Denied []spend.Call
}

// blocked is one site a run was refused, and how often it tried.
type blocked struct {
	Host  string
	Times int
}

// Sites is each refused site once, in the order it was first tried, since a
// harness retrying one address reads as a list of the same line otherwise.
func (c calls) Sites() []blocked {
	var sites []blocked
	at := map[string]int{}
	for _, call := range c.Denied {
		host := strings.TrimSuffix(call.Host, ":443")
		if i, seen := at[host]; seen {
			sites[i].Times++
			continue
		}
		at[host] = len(sites)
		sites = append(sites, blocked{Host: host, Times: 1})
	}
	return sites
}

func callsOf(dir task.Dir) *calls {
	read, err := spend.ReadCalls(dir.OutFile("proxy.jsonl"))
	if err != nil || len(read) == 0 {
		return nil
	}
	ledger := spend.NewLedger(spend.Policy{})
	shown := &calls{}
	for _, call := range read {
		if call.ToModel() {
			shown.Model = append(shown.Model, call)
			ledger.Count("run", call)
		} else if call.Denied != "" {
			shown.Denied = append(shown.Denied, call)
		}
	}
	shown.Tally, _ = ledger.Task("run")
	return shown
}

// hashedFile is one file in out/ beside the hash the manifest claims for it, so
// a reader can hash their own download and compare without fetching the manifest
// as well.
type hashedFile struct {
	Name   string
	SHA256 string
}

// mostHashed is how many files of a record the page lists with their fingerprints; the proof says how many there are.
const mostHashed = 1000

// hashed pairs what is on disk with what the manifest says, for the files the manifest names, at most mostHashed of them. A file it
// does not name, as manifest.json, which cannot hash itself, or anything that appeared after the run, which `gusto verify` reports,
// is not listed. cut says more files were named than are listed.
func hashed(names []string, manifest *record.Manifest) (files []hashedFile, cut bool) {
	claimed := map[string]string{}
	for _, entry := range entriesOf(manifest) {
		claimed[entry.Name] = entry.SHA256
	}
	files = make([]hashedFile, 0, min(len(names), mostHashed))
	for _, name := range names {
		sum := claimed[name]
		switch {
		case sum == "":
		case len(files) < mostHashed:
			files = append(files, hashedFile{Name: name, SHA256: sum})
		default:
			cut = true
		}
	}
	return files, cut
}

func listing(dir task.Dir) []string {
	if info, err := os.Lstat(dir.Out()); err != nil || !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(dir.Out())
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && !task.IsPart(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	return names
}

// talkAround places a turn in its conversation: which message it was, and the ones either side.
func (s *Server) talkAround(thread instance.Thread, id string) talkView {
	around := talkView{Name: s.nameOf(thread), Of: len(thread.Turns)}
	for i, turn := range thread.Turns {
		if turn != id {
			continue
		}
		around.Place = i + 1
		if i > 0 {
			around.Before = thread.Turns[i-1]
		}
		if i+1 < len(thread.Turns) {
			around.After = thread.Turns[i+1]
		}
	}
	return around
}
