package web

import (
	"container/list"
	"os"
	"sync"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostCachedPatches is how many patches' summaries are kept; past it, the one used longest ago is dropped and read again if asked.
const mostCachedPatches = 4096

// patchCache keeps what each patch of a record says, so a conversation reads a turn's patch once and not on every load: a patch
// holds whole binary files and can be large. A patch is known by its path, size and time, so one written again is read afresh.
type patchCache struct {
	mu      sync.Mutex
	entries map[string]*list.Element
	// used holds a *cachedPatch per entry, most recently used first.
	used *list.List
}

type cachedPatch struct {
	path     string
	size     int64
	modified time.Time
	summary  patchSummary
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
	c.keep(&cachedPatch{path: path, size: info.Size(), modified: info.ModTime(), summary: summary})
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
		c.used.Remove(element)
	}
	c.entries[entry.path] = c.used.PushFront(entry)
	for c.used.Len() > mostCachedPatches {
		oldest := c.used.Back()
		c.used.Remove(oldest)
		delete(c.entries, oldest.Value.(*cachedPatch).path)
	}
}
