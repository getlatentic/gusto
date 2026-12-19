package web

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/record"
	"github.com/getlatentic/gusto/pkg/harness"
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
	ID string `json:"id,omitempty"`
	// Failed and Worked are how the call went, as the agent said on the call itself or on a line of its own that names it; a
	// call the agent never said the end of is neither.
	Failed bool `json:"failed,omitempty"`
	Worked bool `json:"worked,omitempty"`
}

// outcome is a line that says how a call named earlier went.
type outcome struct {
	Of     string `json:"of"`
	Failed bool   `json:"failed"`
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

// ranBy reads what a run did, and how each call went. It is bounded, because a harness that loops can write thousands, and
// the file itself is one link away: it keeps the first calls, and reads on past them only for how those went. A line too long to
// read is passed over and the lines after it are read.
func ranBy(dir task.Dir) []ran {
	file, err := dir.OpenOut("commands.jsonl")
	if err != nil {
		return nil
	}
	defer file.Close()
	var calls ranCalls
	read := 0
	eachLongLine(file, mostStepLine, func(line []byte, tooLong bool) bool {
		if !tooLong {
			calls.add(line)
		}
		read++
		return read < mostLines && !calls.complete()
	})
	return calls.done
}

// ranByCounted is what a run did last, for a person watching it: its last 200 steps, since the newest are what they need, and
// how many steps the run took in all. A line that says how a call went is not a step.
func ranByCounted(dir task.Dir) ([]ran, int) {
	file, err := dir.OpenOut("commands.jsonl")
	if err != nil {
		return nil, 0
	}
	defer file.Close()
	const most = 200
	var done []ran
	total := 0
	eachLongLine(file, mostStepLine, func(line []byte, tooLong bool) bool {
		var one ran
		if tooLong {
			total++
			return true
		}
		if json.Unmarshal(line, &one) != nil || one.Tool == "" {
			return true
		}
		total++
		// The oldest are dropped in a batch, so the cost of keeping the last most steps is spread over the steps read.
		if len(done) == 2*most {
			done = append(done[:0], done[most:]...)
		}
		done = append(done, one)
		return true
	})
	return done[max(len(done)-most, 0):], total
}

// mostStepLine is the longest line of the record of commands that is read; a longer one is counted as a step and not shown.
const mostStepLine = 4 << 20

// eachLongLine gives each line of a reader to take, and says of a line longer than most that it was too long, with none of its
// text. A line that is too long does not stop the lines after it from being read; take says whether to read on.
func eachLongLine(in io.Reader, most int, take func(line []byte, tooLong bool) bool) {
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
		if !take(line, tooLong) {
			return
		}
		line, tooLong = line[:0], false
	}
}

// lastStepBefore is where in the transcript the last call that ran before its first limit bytes ran. The calls are written as
// they run, each at the transcript's length then, so it is the latest such call, and it reads the file from its end: a turn
// keeps no more than its first mostCalls calls for the page, and its last words come after the last of all of them. It finds
// none when no call ran before then within the last tailRead bytes, or when a call does not say where it ran.
func lastStepBefore(dir task.Dir, limit int) (int, bool) {
	file, err := os.Open(dir.OutFile("commands.jsonl"))
	if err != nil {
		return 0, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, false
	}
	from := max(info.Size()-tailRead, 0)
	tail := make([]byte, info.Size()-from)
	if n, _ := file.ReadAt(tail, from); n < len(tail) {
		return 0, false
	}
	lines := bytes.Split(tail, []byte("\n"))
	if from > 0 {
		lines = lines[1:]
	}
	for i := len(lines) - 1; i >= 0; i-- {
		var call struct {
			Tool string `json:"tool"`
			At   *int64 `json:"at"`
		}
		if json.Unmarshal(lines[i], &call) != nil || call.Tool == "" {
			continue
		}
		if call.At == nil {
			return 0, false
		}
		if int(*call.At) < limit {
			return int(*call.At), true
		}
	}
	return 0, false
}

// tailRead is how much of the end of a run's calls lastStepBefore reads.
const tailRead = 256 * 1024

const (
	mostCalls = 200
	// mostLines bounds the reading when calls that were kept never say how they went.
	mostLines = 10 * mostCalls
)

// ranCalls is what ranBy has read so far: the calls kept, where each named one is, and how many have not said how they went.
type ranCalls struct {
	done    []ran
	byID    map[string]int
	waiting int
}

func (c *ranCalls) complete() bool { return len(c.done) == mostCalls && c.waiting == 0 }

// add takes one line: a call, kept while there is room, or how a kept call went.
func (c *ranCalls) add(line []byte) {
	var one ran
	if json.Unmarshal(line, &one) != nil {
		return
	}
	if one.Tool == "" {
		c.settle(line)
		return
	}
	if len(c.done) == mostCalls {
		return
	}
	ended, failed := harness.Outcome(one.Status)
	one.Failed, one.Worked = failed, ended && !failed
	if one.ID != "" {
		if c.byID == nil {
			c.byID = map[string]int{}
		}
		c.byID[one.ID] = len(c.done)
		c.waiting++
	}
	c.done = append(c.done, one)
}

// settle marks the call an outcome line names with how it went.
func (c *ranCalls) settle(line []byte) {
	var told outcome
	if json.Unmarshal(line, &told) != nil {
		return
	}
	at, found := c.byID[told.Of]
	if !found {
		return
	}
	delete(c.byID, told.Of)
	c.waiting--
	c.done[at].Failed, c.done[at].Worked = told.Failed, !told.Failed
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
