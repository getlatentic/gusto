package runner

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// turnGit is how the runner reads the trees it tells a turn's changes apart with: in its own repository, the agent's objects
// borrowed, and within limits, because a few small objects the agent wrote can make a tree of a billion paths or a file of
// gigabytes.
type turnGit struct {
	dir task.Dir
	env []string
	// mostFile is the largest file git may read whole.
	mostFile int64
	// mostEntries is the most paths one comparison of two trees may list.
	mostEntries int
	// skip is each folder git is not to read an ignore file in: a nested repository, or a folder the scan could not read. It is
	// kept and matched in lower case, as a file system that ignores case would match it.
	skip map[string]bool
	// repo is the agent's repository, read as files, and hashLen the bytes of its objects' names.
	repo    agentRepo
	hashLen int
}

// skipped is the folders the scan kept git out of.
func skipped(scan folderScan) map[string]bool {
	skip := map[string]bool{}
	for _, folders := range [][]string{scan.nested, scan.unreadable} {
		for _, folder := range folders {
			skip[strings.ToLower(folder)] = true
		}
	}
	return skip
}

// readable says whether git may read the ignore files on a path's way: none of the folders it is in is one to skip.
func (g turnGit) readable(file string) bool {
	for folder := path.Dir(file); folder != "." && folder != "/"; folder = path.Dir(folder) {
		if g.skip[strings.ToLower(folder)] {
			return false
		}
	}
	return true
}

var errTooManyEntries = errors.New("the trees differ in more paths than the runner reads")

// mostEntriesFor is the most paths a comparison may list for a turn whose working folder held files files at its start and its end
// together: the trees the runner compares are the folder's, as the turn found and left it, and what was brought, which a pull also
// checks out into the folder. A turn that deleted a folder lists every file of it.
func mostEntriesFor(files int) int { return 2*files + 100_000 }

// indexEntries is how many files the runner's index holds, as its header says: the working folder as last staged.
func indexEntries(dir task.Dir) (int, error) {
	file, err := os.Open(filepath.Join(objectsOf(dir), "index"))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	header := make([]byte, 12)
	if _, err := file.Read(header); err != nil {
		return 0, err
	}
	if !bytes.Equal(header[:4], []byte("DIRC")) {
		return 0, errors.New("the runner's index has no header")
	}
	return int(binary.BigEndian.Uint32(header[8:12])), nil
}

// changes is each path that differs between two trees, read as git writes them and refused past mostEntries.
func (g turnGit) changes(ctx context.Context, from, to string, filter ...string) ([]rawEntry, error) {
	records := newRawRecords(g.mostEntries)
	args := append(append([]string{"diff-tree", "-r", "-z", "--no-renames"}, filter...), from, to)
	err := gitTo(ctx, records, g.env, nil, args...)
	if records.over {
		return nil, errTooManyEntries
	}
	return records.entries, err
}

// filesFit refuses when a file that differs between from and to, on either side, is larger than mostFile, before git reads it whole
// to merge or compare it.
func (g turnGit) filesFit(ctx context.Context, from, to string) error {
	entries, err := g.changes(ctx, from, to)
	if err != nil {
		return err
	}
	objects := blobsOf(entries)
	if objects == "" {
		return nil
	}
	sizes, err := gitOut(ctx, g.env, strings.NewReader(objects), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return err
	}
	return sizesFit(sizes, g.mostFile)
}

// rawRecords reads `git diff-tree -r -z` output as it is written: a ":mode mode object object status" field, then the path, each
// ended by NUL. Past most entries it takes no more, and git, its output refused, stops.
type rawRecords struct {
	nulSplitter
	most int
	// held is the bytes of path held, at most most*mostAveragePath, so many long paths cost no more than many short ones may.
	held    int
	over    bool
	meta    string
	entries []rawEntry
}

// mostAveragePath is how long the paths of a listing may be on average, many times what real trees hold.
const mostAveragePath = 256

func newRawRecords(most int) *rawRecords {
	records := &rawRecords{most: most}
	records.take = records.field
	return records
}

func (r *rawRecords) field(field string) error {
	if r.meta == "" {
		r.meta = field
		return nil
	}
	meta := strings.Fields(strings.TrimPrefix(r.meta, ":"))
	r.meta = ""
	if len(meta) != 5 {
		return nil
	}
	r.held += len(field)
	if len(r.entries) >= r.most || r.held > r.most*mostAveragePath {
		r.over = true
		return fmt.Errorf("more than %d paths, or %d bytes of them", r.most, r.most*mostAveragePath)
	}
	r.entries = append(r.entries, rawEntry{mode: meta[0], object: meta[2], newMode: meta[1], newObject: meta[3], path: field})
	return nil
}
