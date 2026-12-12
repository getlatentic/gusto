package tasks

import (
	"errors"
	"fmt"
	"slices"
	"sort"
)

// ErrStarted is the answer to changing a task that is no longer waiting: it has started, or it is over.
var ErrStarted = errors.New("that message is no longer waiting, so it can no longer be changed")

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

// Ahead puts a queued task before every other task queued in its conversation, so it is the next of them the queue takes. The
// conversation's queued tasks trade their places in line among themselves: the task takes the earliest, and those it passed
// move back one, so no task of another conversation, routine or person is passed. Two of them sharing a place, which only a
// crash part way through an earlier Ahead leaves, are told apart again: the last of them take new places at the end of the
// line.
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
	places := append([]Record{record}, passed...)
	seqs := i.placesOf(places)
	moved := make([]Record, len(places))
	for at := range places {
		moved[at] = places[at]
		moved[at].Seq = seqs[at]
	}
	if err := i.writeAll(moved, places); err != nil {
		return Record{}, err
	}
	for _, each := range moved {
		i.records[each.ID] = each
		i.mirrored(each)
	}
	return places[0], nil
}

// placesOf is the places in line that tasks hold, earliest first, one for each task: a place two of them share is handed out
// once, and a new place at the end of the line stands in for the other. The lock is held.
func (i *Index) placesOf(records []Record) []int64 {
	held := map[int64]bool{}
	var seqs []int64
	for _, record := range records {
		if !held[record.Seq] {
			held[record.Seq] = true
			seqs = append(seqs, record.Seq)
		}
	}
	slices.Sort(seqs)
	for len(seqs) < len(records) {
		seqs = append(seqs, i.seq)
		i.seq++
	}
	return seqs
}

// writeAll writes each record's state, and writes back what was there when one cannot be written, so a task's place in line
// is never shared with another. The lock is held.
func (i *Index) writeAll(records, was []Record) error {
	for at, record := range records {
		if err := write(record.Dir(i.root), record); err != nil {
			for back := range at {
				_ = write(was[back].Dir(i.root), was[back])
			}
			return err
		}
	}
	return nil
}

// queuedBefore is the tasks queued in a task's conversation ahead of it, in the order the queue takes them. The lock is held.
func (i *Index) queuedBefore(record Record) []Record {
	var before []Record
	for _, other := range i.records {
		if other.State == Queued && other.Lane() == record.Lane() && other.Thread == record.Thread && TakenBefore(other, record) && !i.committed[other.ID] {
			before = append(before, other)
		}
	}
	sort.Slice(before, func(a, b int) bool { return TakenBefore(before[a], before[b]) })
	return before
}

// Drop ends a queued task before it starts, interrupted by who dropped it, as a message taken back. A task that has started
// is refused, and goes on: stopping it is a different thing to ask.
func (i *Index) Drop(id, by string) (Record, error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, err := i.waiting(id)
	if err != nil {
		return Record{}, err
	}
	return i.endQueued(record, by)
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
