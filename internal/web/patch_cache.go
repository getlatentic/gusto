package web

import (
	"container/list"
	"fmt"
	"os"
	"sync"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// mostCachedBytes is about how much memory the cache may take; past it, the entry used longest ago is dropped and read again if
// asked. An entry larger than a quarter of it, a patch of some 200,000 files, is not kept, so one huge patch cannot push out every
// other; a turn that changed more is read again on each request.
const mostCachedBytes = 128 << 20

// perEntryBytes is about what an entry costs besides what it holds: its key, list element and map entry.
const perEntryBytes = 256

// perNameBytes is about what a summary holds for each path besides its name: a hash, a map entry and a slice entry.
const perNameBytes = 96

// patchCache keeps what is read from turns' patches, so a conversation reads a turn's patch once and not on every load: a patch
// holds whole binary files and can be large. It keeps two kinds of entry: a patch's whole summary, for the changes page, and a
// turn's view, the little a conversation shows of a turn's changes. An entry is known by its key and by the size and time of the
// files it was read from, so a file written again is read afresh.
type patchCache struct {
	mu      sync.Mutex
	bytes   int
	entries map[string]*list.Element
	// used holds a *cachedEntry per entry, most recently used first.
	used *list.List
}

type cachedEntry struct {
	key, stamp string
	value      any
	bytes      int
}

func newPatchCache() *patchCache {
	return &patchCache{entries: map[string]*list.Element{}, used: list.New()}
}

// summary is what the record's patch says, read only when it is not kept already. The patch is read with no lock held.
func (c *patchCache) summary(dir task.Dir, name string) patchSummary {
	if !dir.PlainOut(name) {
		return patchSummary{}
	}
	stamp, ok := stampOf(dir, name)
	if !ok {
		return patchSummary{}
	}
	key := "summary\x00" + dir.OutFile(name)
	if kept, found := c.kept(key, stamp); found {
		return kept.(patchSummary)
	}
	summary := summarizePatch(dir, name)
	if summary.unread {
		return summary
	}
	c.keep(&cachedEntry{key: key, stamp: stamp, value: summary, bytes: perEntryBytes + len(key) + summaryBytes(summary)})
	return summary
}

// turnView is the little a conversation shows of a turn's changes, read from its patches when they are not kept already.
func (c *patchCache) turnView(dir task.Dir) turnPatchView {
	own, _ := stampOf(dir, runner.OwnPatch)
	whole, _ := stampOf(dir, "diff.patch")
	unstaged, _ := stampOf(dir, runner.UnstagedList)
	key, stamp := "view\x00"+dir.Out(), own+"\x00"+whole+"\x00"+unstaged
	if kept, found := c.kept(key, stamp); found {
		return kept.(turnPatchView)
	}
	view, unread := c.readTurnView(dir)
	if unread {
		return view
	}
	c.keep(&cachedEntry{key: key, stamp: stamp, value: view, bytes: perEntryBytes + len(key) + view.size()})
	return view
}

// readTurnView reads the view, and says whether a patch could not be read to its end, so the view is not kept.
func (c *patchCache) readTurnView(dir task.Dir) (turnPatchView, bool) {
	var view turnPatchView
	whole := c.summary(dir, "diff.patch")
	unread := whole.unread
	if !dir.PlainOut(runner.OwnPatch) {
		view = viewOf(whole, nil, nil)
	} else {
		own := c.summary(dir, runner.OwnPatch)
		left, mixed := againstWhole(own, whole)
		view, unread = viewOf(own, left, mixed), unread || own.unread
	}
	unstaged, unreadList := unstagedOf(dir)
	view.Unrecorded, view.UnrecordedAll = unstaged.Count, unstaged.All
	return view, unread || unreadList
}

// stampOf tells one version of a record's file from another: its size and time.
func stampOf(dir task.Dir, name string) (string, bool) {
	info, err := os.Stat(dir.OutFile(name))
	if err != nil || !dir.PlainOut(name) {
		return "", false
	}
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano()), true
}

// summaryBytes is about how many bytes a summary keeps in memory.
func summaryBytes(summary patchSummary) int {
	size := 0
	for _, names := range [][]string{summary.Names, summary.Deleted, summary.Sources} {
		for _, name := range names {
			size += len(name) + perNameBytes
		}
	}
	return size
}

func (c *patchCache) kept(key, stamp string) (any, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	element, found := c.entries[key]
	if !found || element.Value.(*cachedEntry).stamp != stamp {
		return nil, false
	}
	c.used.MoveToFront(element)
	return element.Value.(*cachedEntry).value, true
}

func (c *patchCache) keep(entry *cachedEntry) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, found := c.entries[entry.key]; found {
		c.drop(element)
	}
	if entry.bytes > mostCachedBytes/4 {
		return
	}
	c.entries[entry.key] = c.used.PushFront(entry)
	c.bytes += entry.bytes
	for c.bytes > mostCachedBytes {
		c.drop(c.used.Back())
	}
}

func (c *patchCache) drop(element *list.Element) {
	entry := element.Value.(*cachedEntry)
	c.used.Remove(element)
	delete(c.entries, entry.key)
	c.bytes -= entry.bytes
}
