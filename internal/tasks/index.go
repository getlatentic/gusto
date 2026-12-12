package tasks

import (
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/getlatentic/gusto/internal/quota"
	"github.com/getlatentic/gusto/internal/record"
)

// Index is every task under one directory. One process owns it, so a mutex is
// the whole of the concurrency story: a second runner is what would earn a
// database, and there is not one yet.
type Index struct {
	root    string
	guard   sync.Mutex
	records map[string]Record
	// seq is the arrival order the next task gets, so two tasks submitted in one
	// second still run in the order they were sent.
	seq    int64
	limits Limits
	// quota is what the whole server may run, when it is under one.
	quota *quota.File
	// finished and the two times below are counted since this server started,
	// for the metrics: what is on disk says how a task ended, and not how many
	// ended today.
	finished                  map[State]int64
	lastStarted, lastFinished int64
	// committed are the running tasks whose work is final, which cannot be stopped any more. See Commit.
	committed map[string]bool
	// pump copies each change to a Mirror, when there is one.
	pump *pump
	// finishers are told of each task that ends, after its record is written.
	finishers []func(Record)
	// changers are told of every change to a record, as it is made. Removing a task is not one: only a finished task is removed,
	// and its record is already as it will stay.
	changers []func(Record)
	// recovered are the records Open found running, with nobody running them, and ended as interrupted.
	recovered []Record
}

// OnChange has watch told of every change to a record, in the order the changes were made: a task added, started, stopped or
// finished. It is called with the index's lock held, so it must only note the change and return.
func (i *Index) OnChange(watch func(Record)) {
	i.guard.Lock()
	defer i.guard.Unlock()
	i.changers = append(i.changers, watch)
}

// Recovered is the tasks that were running when the server before this one stopped, which Open ended as interrupted.
func (i *Index) Recovered() []Record {
	i.guard.Lock()
	defer i.guard.Unlock()
	return append([]Record(nil), i.recovered...)
}

// OnFinish has finish told of every task that ends, once its record is written. It is called outside the index's lock, so it
// may add a task.
func (i *Index) OnFinish(finish func(Record)) {
	i.guard.Lock()
	defer i.guard.Unlock()
	i.finishers = append(i.finishers, finish)
}

// Open reads what is on disk, and lets the record decide.
//
// A container is a child of the container runtime, not of this server, so a task
// whose server was killed often runs on, finishes the check and writes its
// manifest. Calling that interrupted because the state file still says running
// would throw away a verdict that is on disk. A task is only interrupted when it
// left no manifest behind.
func Open(root string) (*Index, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	index := &Index{root: root, records: map[string]Record{}, finished: map[State]int64{}, committed: map[string]bool{}}
	sweepRemoving(root)
	found, rebuilt, err := readTasks(root)
	if err != nil {
		return nil, err
	}
	if err := repairTorn(root, rebuilt); err != nil {
		return nil, err
	}
	for _, record := range found {
		if record.State == Running {
			record = ended(record, root)
			if err := write(record.Dir(root), record); err != nil {
				return nil, err
			}
			index.recovered = append(index.recovered, record)
		}
		index.records[record.ID] = record
	}
	index.number()
	return index, nil
}

// number gives every task an arrival order, and says what the next one is.
func (i *Index) number() { i.seq = renumber(i.records) }

// renumber gives a task written before Seq existed one. They are numbered by the clock and then by name:
// arbitrary between two of the same second, but the same on every read, and always before anything queued
// since. It says what the next task's number is.
func renumber(records map[string]Record) int64 {
	var missing []Record
	next := int64(1)
	for id := range records {
		if record := records[id]; record.Seq == 0 {
			missing = append(missing, record)
		} else if record.Seq >= next {
			next = record.Seq + 1
		}
	}
	sort.Slice(missing, func(a, b int) bool {
		if missing[a].Queued != missing[b].Queued {
			return missing[a].Queued < missing[b].Queued
		}
		return missing[a].ID < missing[b].ID
	})
	for at, record := range missing {
		record.Seq = int64(at) - int64(len(missing))
		records[record.ID] = record
	}
	return next
}

func (i *Index) Root() string { return i.root }

// Add writes a new task's state and takes it into the index.
func (i *Index) Add(record Record) error {
	i.guard.Lock()
	defer i.guard.Unlock()
	if _, taken := i.records[record.ID]; taken {
		return fmt.Errorf("a task called %s is already here", record.ID)
	}
	// The check that counts: two tasks asked for together both passed the one in
	// Reserve, and only one of them may pass this.
	if err := i.overQuota(time.Now()); err != nil {
		return err
	}
	if record.Seq == 0 {
		record.Seq = i.seq
		i.seq++
	}
	if err := write(record.Dir(i.root), record); err != nil {
		return err
	}
	i.records[record.ID] = record
	i.mirrored(record)
	return nil
}

func (i *Index) Get(id string) (Record, bool) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, found := i.records[id]
	return record, found
}

// FindKey is the task the asker already made with this request id, so that a send made twice is one task. An id is the
// asker's own: the same words from somebody else are another request.
func (i *Index) FindKey(asked, key string) (Record, bool) {
	if key == "" {
		return Record{}, false
	}
	i.guard.Lock()
	defer i.guard.Unlock()
	for _, record := range i.records {
		if record.Key == key && record.Asked == asked {
			return record, true
		}
	}
	return Record{}, false
}

// List is newest first, which is the order a person reads.
func (i *Index) List() []Record {
	i.guard.Lock()
	defer i.guard.Unlock()
	all := make([]Record, 0, len(i.records))
	for _, record := range i.records {
		all = append(all, record)
	}
	sort.Slice(all, func(a, b int) bool { return all[a].Queued > all[b].Queued })
	return all
}

// Unfinished is every task of one lane that is queued or running, such as one room agent's turns.
func (i *Index) Unfinished(lane string) []Record {
	i.guard.Lock()
	defer i.guard.Unlock()
	var found []Record
	for _, record := range i.records {
		if !record.State.Done() && record.Lane() == lane {
			found = append(found, record)
		}
	}
	return found
}

// Claim takes the oldest queued task and marks it running, so two workers cannot
// take the same one.
func (i *Index) Claim() (Record, bool, error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	now := i.running()
	var oldest *Record
	for id := range i.records {
		record := i.records[id]
		if record.State != Queued {
			continue
		}
		if _, held := i.hold(record, now); held {
			continue
		}
		if oldest == nil || TakenBefore(record, *oldest) {
			taken := record
			oldest = &taken
		}
	}
	if oldest == nil {
		return Record{}, false, nil
	}
	oldest.State = Running
	oldest.Started = Now()
	// A manifest left by an earlier run of this directory would be read as this
	// run's verdict if this run never reaches the end. The run about to start
	// overwrites the rest of out/ anyway, so the old verdict goes with it.
	if err := os.Remove(oldest.Dir(i.root).OutFile("manifest.json")); err != nil && !os.IsNotExist(err) {
		return Record{}, false, err
	}
	if err := write(oldest.Dir(i.root), *oldest); err != nil {
		return Record{}, false, err
	}
	i.records[oldest.ID] = *oldest
	i.lastStarted = oldest.Started
	i.mirrored(*oldest)
	return *oldest, true, nil
}

// TakenBefore says the queue takes a before b, which is how everything that orders queued tasks orders them. Two tasks never
// share a place in line, but a crash part way through putting one ahead can leave them so, and they are still told apart the
// same way each time.
func TakenBefore(a, b Record) bool {
	return a.Seq < b.Seq || (a.Seq == b.Seq && a.ID < b.ID)
}

// ErrNotStoppable is the answer to stopping a task that is already over.
var ErrNotStoppable = fmt.Errorf("that task is already over")

// ErrEnded is the answer to finishing a task that has already ended: it ends once.
var ErrEnded = fmt.Errorf("that task has already ended")

// Stop marks a task as stopped by somebody. A task that is still queued is over at once, interrupted, and never runs. A task
// that is running is marked, and ends interrupted when its work returns, which the queue arranges after it has told the
// work to stop. It gives the task as it stands, and whether it was running.
func (i *Index) Stop(id, by string) (record Record, wasRunning bool, err error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, found := i.records[id]
	if !found {
		return Record{}, false, fmt.Errorf("no task called %s", id)
	}
	if record.State.Done() {
		return record, false, ErrNotStoppable
	}
	if i.committed[id] {
		return record, false, errKept
	}
	if record.State != Running {
		record, err = i.endQueued(record, by)
		return record, false, err
	}
	record.StoppedBy = by
	if err := write(record.Dir(i.root), record); err != nil {
		return Record{}, false, err
	}
	i.records[id] = record
	i.mirrored(record)
	return record, true, nil
}

// endQueued ends a task that never started, interrupted by who stopped it. The lock is held.
func (i *Index) endQueued(record Record, by string) (Record, error) {
	record.StoppedBy = by
	record.State, record.Exit, record.Ended = Interrupted, -1, Now()
	if err := write(record.Dir(i.root), record); err != nil {
		return Record{}, err
	}
	i.records[record.ID] = record
	i.mirrored(record)
	i.finished[Interrupted]++
	i.lastFinished = record.Ended
	return record, nil
}

// Finish records how a task ended, then tells whoever asked to know.
func (i *Index) Finish(id string, state State, exit int) error {
	record, err := i.finish(id, state, exit)
	if err != nil {
		return err
	}
	i.guard.Lock()
	finishers := append([]func(Record){}, i.finishers...)
	i.guard.Unlock()
	for _, finish := range finishers {
		finish(record)
	}
	return nil
}

func (i *Index) finish(id string, state State, exit int) (Record, error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, found := i.records[id]
	if !found {
		return Record{}, fmt.Errorf("no task called %s", id)
	}
	if record.State.Done() {
		return record, ErrEnded
	}
	// Whoever stopped a task ended it, whatever its work returned. The queue looks before it finishes, and a stop that comes
	// after it looked is caught here, under the same lock Stop takes.
	if record.StoppedBy != "" {
		state, exit = Interrupted, -1
	}
	record.State = state
	record.Exit = exit
	record.Ended = Now()
	if err := write(record.Dir(i.root), record); err != nil {
		return Record{}, err
	}
	delete(i.committed, id)
	i.records[id] = record
	i.mirrored(record)
	i.finished[state]++
	i.lastFinished = record.Ended
	return record, nil
}

// ended asks the task directory how a run that nobody was watching turned out.
func ended(entry Record, root string) Record {
	manifest, err := record.Read(entry.Dir(root))
	// A manifest is this run's only if it was written after this run started.
	// Anything older belongs to a previous run of the same directory, and
	// treating it as a verdict would report work that this run never did.
	if err != nil || manifest.AtUnix < entry.Started {
		// Nothing was left behind, so nothing is known: an exit code of zero
		// would read as success.
		entry.State = Interrupted
		entry.Exit = -1
		entry.Ended = Now()
		return entry
	}
	// The manifest knows when the run ended. The clock at recovery only knows
	// when somebody noticed, which would count the outage as part of the task.
	entry.Ended = manifest.AtUnix
	// A run that was told to stop ended interrupted, whatever its work did before it stopped, as the queue records one it watched.
	if manifest.StoppedBy != "" || entry.StoppedBy != "" {
		entry.State, entry.Exit = Interrupted, -1
		return entry
	}
	// The same rule the runner applied, so a run graded while nobody watched is graded as it would have been.
	entry.Exit = record.Earned(manifest.Check, manifest.HarnessExit, manifest.ModelUnanswered != nil)
	entry.State = Passed
	if entry.Exit != 0 {
		entry.State = Failed
	}
	return entry
}
