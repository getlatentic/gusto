package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
)

// mostAgentIndex is the largest index of the agent's the runner reads to tell which files a sparse checkout leaves out.
const mostAgentIndex = 1 << 30

var errBadIndex = errors.New("the agent's index is not one git writes")

// mostIndexPath is the longest path of the agent's index the runner reads, as long as a file system lets a path be.
const mostIndexPath = 4096

// skipWorktree is each of the paths the agent's index marks skip-worktree, as a sparse checkout marks the files it leaves out of
// the folder, or holds under a folder it keeps as one entry, as a sparse index does. The index is read here, so nothing of the
// agent's runs and no folder entry is expanded. A repository that has no sparse-checkout file marks none, and is not read.
func skipWorktree(ctx context.Context, g turnGit, paths map[string]bool) (map[string]bool, error) {
	if len(paths) == 0 || g.repo.root.root == nil {
		return nil, nil
	}
	if _, err := g.repo.root.Lstat(filepath.Join("info", "sparse-checkout")); err != nil {
		return nil, nil
	}
	index, done, err := openAgentIndex(g)
	if index == nil || err != nil {
		return nil, err
	}
	defer done()
	return index.skipped(ctx, g.mostEntries, paths)
}

// openAgentIndex is a reader of the agent's index, and what closes it; none when there is no index to open.
func openAgentIndex(g turnGit) (*indexReader, func(), error) {
	file, err := g.repo.root.OpenFile("index", os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, nil, nil
	}
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > mostAgentIndex {
		file.Close()
		return nil, nil, errBadIndex
	}
	index := &indexReader{lines: bufio.NewReaderSize(file, mostRecord+16), hashLen: g.hashLen, openShared: g.repo.root.openPlain}
	return index, func() { file.Close() }, nil
}

// agentTracks is each of the paths the agent's index holds an entry for; none when it has no index.
func agentTracks(ctx context.Context, g turnGit, paths map[string]bool) (map[string]bool, error) {
	if len(paths) == 0 || g.repo.root.root == nil {
		return nil, nil
	}
	index, done, err := openAgentIndex(g)
	if index == nil || err != nil {
		return nil, err
	}
	defer done()
	tracked := map[string]bool{}
	err = index.eachEntry(ctx, g.mostEntries, func(entry indexEntry) error {
		if name := string(entry.name); !entry.folder && paths[name] {
			tracked[name] = true
		}
		return nil
	})
	return tracked, err
}

// indexReader reads the entries of a git index, versions 2 to 4, as git writes them: a fixed part of stat data, the mode, the
// object and flags; extended flags when the flags say so; then the path, padded to eight bytes before version 4, and written as
// what it shares with the path before it from version 4.
type indexReader struct {
	lines   *bufio.Reader
	hashLen int
	version uint32
	// previous is the path last read: what version 4 builds the next from, and the buffer each path is read into.
	previous []byte
	// openShared opens a file of the repository's, a split index's shared index.
	openShared func(name string) (*os.File, error)
}

// indexEntry is what the runner reads of one entry: its path, whether it is a folder kept as one entry or a nested repository's
// commit, and whether it is marked skip-worktree.
type indexEntry struct {
	name                   []byte
	folder, gitlink, skips bool
}

// skipped is each of the paths marked skip-worktree, or under a folder entry so marked. It holds nothing for any other entry, so
// its memory grows with the paths asked about, not with the index.
func (r *indexReader) skipped(ctx context.Context, most int, paths map[string]bool) (map[string]bool, error) {
	above := foldersAbove(paths)
	marked, folders := map[string]bool{}, map[string]bool{}
	err := r.eachEntry(ctx, most, func(entry indexEntry) error {
		name := string(bytes.TrimSuffix(entry.name, []byte("/")))
		switch {
		case !entry.skips:
		case entry.folder && above[name]:
			folders[name] = true
		case !entry.folder && paths[name]:
			marked[name] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	under := map[string]bool{}
	for each := range paths {
		if !marked[each] {
			marked[each] = markedFolder(path.Dir(each), folders, under)
		}
	}
	return marked, nil
}

// markedFolder says whether a folder or one above it is marked, remembering each folder it has looked at in under, so that paths
// that share folders look at each once.
func markedFolder(folder string, marked, under map[string]bool) bool {
	if folder == "." {
		return false
	}
	if known, found := under[folder]; found {
		return known
	}
	whether := marked[folder] || markedFolder(path.Dir(folder), marked, under)
	under[folder] = whether
	return whether
}

// foldersAbove is each folder above one of the paths: the only folder entries whose marks matter.
func foldersAbove(paths map[string]bool) map[string]bool {
	above := map[string]bool{}
	for each := range paths {
		for folder := path.Dir(each); folder != "." && !above[folder]; folder = path.Dir(folder) {
			above[folder] = true
		}
	}
	return above
}

func (r *indexReader) header() (int, error) {
	var header [12]byte
	if _, err := io.ReadFull(r.lines, header[:]); err != nil || string(header[:4]) != "DIRC" {
		return 0, errBadIndex
	}
	r.version = binary.BigEndian.Uint32(header[4:8])
	if r.version < 2 || r.version > 4 {
		return 0, errBadIndex
	}
	return int(binary.BigEndian.Uint32(header[8:12])), nil
}

func (r *indexReader) entry() (indexEntry, error) {
	fixed := make([]byte, 40+r.hashLen+2, 40+r.hashLen+4)
	if _, err := io.ReadFull(r.lines, fixed); err != nil {
		return indexEntry{}, errBadIndex
	}
	flags := binary.BigEndian.Uint16(fixed[len(fixed)-2:])
	var entry indexEntry
	mode := binary.BigEndian.Uint32(fixed[24:28])
	entry.folder, entry.gitlink = mode == 0o040000, mode == 0o160000
	if flags&0x4000 != 0 {
		if r.version < 3 {
			return indexEntry{}, errBadIndex
		}
		fixed = fixed[:len(fixed)+2]
		if _, err := io.ReadFull(r.lines, fixed[len(fixed)-2:]); err != nil {
			return indexEntry{}, errBadIndex
		}
		entry.skips = binary.BigEndian.Uint16(fixed[len(fixed)-2:])&0x4000 != 0
	}
	name, err := r.name(len(fixed))
	entry.name = name
	return entry, err
}

// name reads an entry's path, the fixed part before it being that long.
func (r *indexReader) name(fixed int) ([]byte, error) {
	strip := 0
	if r.version == 4 {
		var err error
		if strip, err = r.varint(); err != nil || strip > len(r.previous) {
			return nil, errBadIndex
		}
	}
	rest, err := r.lines.ReadSlice(0)
	if err != nil {
		return nil, fmt.Errorf("%w: a path longer than the runner reads", errBadIndex)
	}
	if r.version == 4 {
		if len(r.previous)-strip+len(rest)-1 > mostIndexPath {
			return nil, fmt.Errorf("%w: a path longer than the runner reads", errBadIndex)
		}
		r.previous = append(r.previous[:len(r.previous)-strip], rest[:len(rest)-1]...)
		return r.previous, nil
	}
	if len(rest)-1 > mostIndexPath {
		return nil, fmt.Errorf("%w: a path longer than the runner reads", errBadIndex)
	}
	// The name is copied into the one buffer the reader keeps, as reading on moves what the reader's slice holds.
	name := append(r.previous[:0], rest[:len(rest)-1]...)
	r.previous = name
	padded := (fixed + len(name) + 8) &^ 7
	if _, err := r.lines.Discard(padded - fixed - len(rest)); err != nil {
		return nil, errBadIndex
	}
	return name, nil
}

// varint reads the number version 4 writes before a path: how many bytes to drop from the end of the path before it.
func (r *indexReader) varint() (int, error) {
	value := 0
	for range 4 {
		c, err := r.lines.ReadByte()
		if err != nil {
			return 0, errBadIndex
		}
		value += int(c & 127)
		if c&128 == 0 {
			return value, nil
		}
		value = (value + 1) << 7
	}
	return 0, errBadIndex
}
