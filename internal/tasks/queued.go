package tasks

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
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

// Ahead puts a queued task before every other task queued in its lane, so it is the next of them the queue takes.
func (i *Index) Ahead(id string) (Record, error) {
	i.guard.Lock()
	defer i.guard.Unlock()
	record, err := i.waiting(id)
	if err != nil {
		return Record{}, err
	}
	first := record.Seq
	for _, other := range i.records {
		if other.State == Queued && other.Lane() == record.Lane() && other.Seq < first {
			first = other.Seq
		}
	}
	if first == record.Seq {
		return record, nil
	}
	record.Seq = first - 1
	if err := write(record.Dir(i.root), record); err != nil {
		return Record{}, err
	}
	i.records[id] = record
	i.mirrored(record)
	return record, nil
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
	return i.takeOut(record)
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
