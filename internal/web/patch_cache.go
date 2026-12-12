package web

import (
	"container/list"
	"os"
	"sync"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostCachedBytes is about how much memory the kept summaries may take; past it, the one used longest ago is dropped and read again
// if asked. A summary larger than an eighth of it is not kept, so one huge patch cannot push out every other.
const mostCachedBytes = 64 << 20

// perNameBytes is about what a summary holds for each path besides its name: a hash, a map entry and a slice entry.
const perNameBytes = 96

// patchCache keeps what each patch of a record says, so a conversation reads a turn's patch once and not on every load: a patch
// holds whole binary files and can be large. A patch is known by its path, size and time, so one written again is read afresh.
type patchCache struct {
	mu      sync.Mutex
	bytes   int
	entries map[string]*list.Element
	// used holds a *cachedPatch per entry, most recently used first.
	used *list.List
}

type cachedPatch struct {
	path     string
	size     int64
	modified time.Time
	summary  patchSummary
	bytes    int
}

// sizeOf is about how many bytes a summary keeps in memory.
func sizeOf(summary patchSummary) int {
	size := 0
	for _, names := range [][]string{summary.Names, summary.Deleted, summary.Sources} {
		for _, name := range names {
			size += len(name) + perNameBytes
		}
	}
	return size
}

func newPatchCache() *patchCache {
	return &patchCache{entries: map[string]*list.Element{}, used: list.New()}
}

// summary is what the record's patch says, read only when it is not kept already. The patch is read with no lock held.
func (c *patchCache) summary(dir task.Dir, name string) patchSummary {
	if c == nil {
		return summarizePatch(dir, name)
	}
	if !dir.PlainOut(name) {
		return patchSummary{}
	}
	path := dir.OutFile(name)
	info, err := os.Stat(path)
	if err != nil {
		return patchSummary{}
	}
	if kept, found := c.kept(path, info); found {
		return kept
	}
	summary := summarizePatch(dir, name)
	c.keep(&cachedPatch{path: path, size: info.Size(), modified: info.ModTime(), summary: summary, bytes: sizeOf(summary)})
	return summary
}

func (c *patchCache) kept(path string, info os.FileInfo) (patchSummary, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, found := c.entries[path]
	if !found {
		return patchSummary{}, false
	}
	entry := element.Value.(*cachedPatch)
	if entry.size != info.Size() || !entry.modified.Equal(info.ModTime()) {
		return patchSummary{}, false
	}
	c.used.MoveToFront(element)
	return entry.summary, true
}

func (c *patchCache) keep(entry *cachedPatch) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, found := c.entries[entry.path]; found {
		c.drop(element)
	}
	if entry.bytes > mostCachedBytes/8 {
		return
	}
	c.entries[entry.path] = c.used.PushFront(entry)
	c.bytes += entry.bytes
	for c.bytes > mostCachedBytes {
		c.drop(c.used.Back())
	}
}

func (c *patchCache) drop(element *list.Element) {
	entry := element.Value.(*cachedPatch)
	c.used.Remove(element)
	delete(c.entries, entry.path)
	c.bytes -= entry.bytes
}
