package tasks

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
)

// ErrStarted is the answer to changing a task that is no longer waiting: it has started, or it is over.
var ErrStarted = errors.New("that message has started, so it can no longer be changed")

// Rewrite gives a queued task what it is asked, and calls files to write the rest of the task's own files, such as its
// spec, before the queue can take it. Both happen under the index's lock, which Claim takes too,
// so a task the queue starts was either written whole or not at all.
func (i *Index) Rewrite(id, brief string, files func(Record) error) (Record, error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, err := i.waiting(id)
	if err != nil {
		return Record{}, err
	}
	record.Brief = brief
	if err := files(record); err != nil {
		return Record{}, err
	}
	if err := write(record.Dir(i.root), record); err != nil {
		return Record{}, err
	}
	i.records[id] = record
	i.mirrored(record)
	return record, nil
}

// Ahead puts a queued task before every other task queued in its lane, so it is the next of them the queue takes. The lane's
// queued tasks trade their places in line among themselves: the task takes the earliest, and those it passed move back one,
// so no task of any other lane is passed and no two tasks share a place.
func (i *Index) Ahead(id string) (Record, error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, err := i.waiting(id)
	if err != nil {
		return Record{}, err
	}
	passed := i.queuedBefore(record)
	if len(passed) == 0 {
		return record, nil
	}
	// Each takes the place of the one after it, and the task the first place.
	places := append([]Record{record}, passed...)
	seqs := make([]int64, len(places))
	for at, each := range places {
		seqs[(at+len(places)-1)%len(places)] = each.Seq
	}
	for at := range places {
		places[at].Seq = seqs[at]
		if err := write(places[at].Dir(i.root), places[at]); err != nil {
			return Record{}, err
		}
		i.records[places[at].ID] = places[at]
		i.mirrored(places[at])
	}
	return places[0], nil
}

// queuedBefore is the tasks queued in a task's lane ahead of it, in the order the queue takes them. The lock is held.
func (i *Index) queuedBefore(record Record) []Record {
	var before []Record
	for _, other := range i.records {
		if other.State == Queued && other.Lane() == record.Lane() && other.Seq < record.Seq && !i.committed[other.ID] {
			before = append(before, other)
		}
	}
	sort.Slice(before, func(a, b int) bool { return before[a].Seq < before[b].Seq })
	return before
}

// Withdraw takes a queued task away as if it had never been asked: out of the index and off the disk, before the queue
// can take it. A task that has started is refused, and goes on.
func (i *Index) Withdraw(id string) error {
	gone, err := i.withdraw(id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(gone); err != nil {
		slog.Warn("a withdrawn task's files could not be deleted, and are left for the next start", "dir", gone, "error", err)
	}
	return nil
}

func (i *Index) withdraw(id string) (string, error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, err := i.waiting(id)
	if err != nil {
		return "", err
	}
	gone, err := i.takeOut(record)
	if err != nil {
		return "", err
	}
	for _, watch := range i.withdrawers {
		watch(record)
	}
	return gone, nil
}

// OnWithdraw has watch told of each queued task taken away before it started, which no change to a record says. It is
// called with the index's lock held, so it must only note the task and return.
func (i *Index) OnWithdraw(watch func(Record)) {
	i.guard.Lock()
	defer i.guard.Unlock()
	i.withdrawers = append(i.withdrawers, watch)
}

// waiting is a task that is queued and may still be changed, read under the index's lock.
func (i *Index) waiting(id string) (Record, error) {
	record, found := i.records[id]
	switch {
	case !found:
		return Record{}, fmt.Errorf("no task called %s", id)
	case record.State != Queued || i.committed[id]:
		return Record{}, ErrStarted
	}
	return record, nil
}
