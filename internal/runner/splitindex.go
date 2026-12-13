package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os"
)

// mostSplitLink is the largest link extension of a split index the runner reads: a shared index's name and two bitmaps.
const mostSplitLink = 16 << 20

// eachEntry gives take each entry of the index as git reads it, at most most of them. A split index, as core.splitIndex makes,
// holds only what changed since its shared index was written: first the entries that replace one of the shared index's, with no
// name of their own, then new ones. Its link extension, the first after its entries, names the shared index and which of that
// index's entries are replaced or deleted.
func (r *indexReader) eachEntry(ctx context.Context, most int, take func(indexEntry) error) error {
	count, err := r.header()
	if err != nil {
		return err
	}
	if count > most {
		return errTooManyEntries
	}
	replacing, err := r.ownEntries(ctx, count, take)
	if err != nil {
		return err
	}
	link, err := r.splitLink(most)
	if err != nil || link == nil {
		return err
	}
	return r.eachShared(ctx, most, link, replacing, take)
}

// ownEntries gives take each of the index's count entries that has a name, and is the marks of each that has none: in a split
// index, those that replace a shared index's entries, in order.
func (r *indexReader) ownEntries(ctx context.Context, count int, take func(indexEntry) error) ([]indexEntry, error) {
	var replacing []indexEntry
	for i := range count {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		entry, err := r.entry()
		if err != nil {
			return nil, err
		}
		if len(entry.name) == 0 {
			replacing = append(replacing, indexEntry{folder: entry.folder, gitlink: entry.gitlink, skips: entry.skips})
		} else if err := take(entry); err != nil {
			return nil, err
		}
	}
	return replacing, nil
}

// splitIndexLink is what a split index's link extension says: the shared index's name, and the bitmaps of its entries deleted and
// replaced.
type splitIndexLink struct {
	shared            []byte
	deleted, replaced bitmap
}

// splitLink reads the link extension when the index has one.
func (r *indexReader) splitLink(most int) (*splitIndexLink, error) {
	var header [8]byte
	if _, err := io.ReadFull(r.lines, header[:]); err != nil || string(header[:4]) != "link" {
		return nil, nil
	}
	size := int(binary.BigEndian.Uint32(header[4:]))
	if size < r.hashLen || size > mostSplitLink {
		return nil, errBadIndex
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r.lines, data); err != nil {
		return nil, errBadIndex
	}
	link := &splitIndexLink{shared: data[:r.hashLen]}
	if bytes.Count(link.shared, []byte{0}) == r.hashLen {
		// A link to no shared index: every entry is the index's own.
		return nil, nil
	}
	rest := data[r.hashLen:]
	var err error
	if len(rest) > 0 {
		if link.deleted, rest, err = readEWAH(rest, most); err != nil {
			return nil, err
		}
		if link.replaced, _, err = readEWAH(rest, most); err != nil {
			return nil, err
		}
	}
	return link, nil
}

// eachShared gives take each entry of the shared index the link names that is not deleted, with the marks of the entry that
// replaces it, if one does.
func (r *indexReader) eachShared(ctx context.Context, most int, link *splitIndexLink, replacing []indexEntry,
	take func(indexEntry) error) error {
	file, err := r.openShared("sharedindex." + hex.EncodeToString(link.shared))
	if err != nil {
		return errBadIndex
	}
	defer file.Close()
	shared, count, err := r.sharedReader(file, most)
	if err != nil {
		return err
	}
	for i := range count {
		if i%256 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		entry, err := shared.entry()
		if err == nil {
			err = link.apply(i, &entry, &replacing, take)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// sharedReader reads a shared index of the index's hash, of at most most entries, and is how many it has.
func (r *indexReader) sharedReader(file *os.File, most int) (*indexReader, int, error) {
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > mostAgentIndex {
		return nil, 0, errBadIndex
	}
	shared := &indexReader{lines: bufio.NewReaderSize(file, mostRecord+16), hashLen: r.hashLen}
	count, err := shared.header()
	if err != nil || count > most {
		return nil, 0, errBadIndex
	}
	return shared, count, nil
}

// apply gives take the shared index's entry at, unless the link deletes it, with the marks of the next of replacing when the link
// replaces it.
func (link *splitIndexLink) apply(at int, entry *indexEntry, replacing *[]indexEntry, take func(indexEntry) error) error {
	if link.replaced.has(at) {
		if len(*replacing) == 0 {
			return errBadIndex
		}
		next := (*replacing)[0]
		*replacing = (*replacing)[1:]
		entry.folder, entry.gitlink, entry.skips = next.folder, next.gitlink, next.skips
	}
	if link.deleted.has(at) {
		return nil
	}
	return take(*entry)
}

// bitmap is a set of small numbers, bit i of word i/64 saying whether i is in it.
type bitmap []uint64

func (b bitmap) has(i int) bool { return i/64 < len(b) && b[i/64]>>(uint(i)%64)&1 == 1 }

// readEWAH reads a bitmap as git writes it, run-length compressed (EWAH): its size in bits, a count of 64-bit words, the words,
// and where the last marker is. Each marker word says, in bit 0, whether a run is of ones or zeros, in the next 32 bits how many
// words the run is, and in the last 31 how many plain words follow it. It is not grown past most bits.
func readEWAH(data []byte, most int) (bitmap, []byte, error) {
	if len(data) < 8 {
		return nil, nil, errBadIndex
	}
	bits, words := int(binary.BigEndian.Uint32(data)), int(binary.BigEndian.Uint32(data[4:]))
	if bits > most+64 || len(data) < 8+8*words+4 {
		return nil, nil, errBadIndex
	}
	raw, rest := data[8:8+8*words], data[8+8*words+4:]
	most64 := (bits + 63) / 64
	set := make(bitmap, 0, most64)
	for at := 0; at < words; {
		marker := binary.BigEndian.Uint64(raw[at*8:])
		run, literals := int(marker>>1&0xffffffff), int(marker>>33)
		if len(set)+run+literals > most64 || at+1+literals > words {
			return nil, nil, errBadIndex
		}
		fill := uint64(0)
		if marker&1 == 1 {
			fill = ^uint64(0)
		}
		for range run {
			set = append(set, fill)
		}
		for k := range literals {
			set = append(set, binary.BigEndian.Uint64(raw[(at+1+k)*8:]))
		}
		at += 1 + literals
	}
	return set, rest, nil
}
