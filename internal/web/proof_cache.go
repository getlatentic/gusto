package web

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostProofs is how many records' checked proofs are kept.
const mostProofs = 512

// proofCache keeps the proof of each record as it was checked, until a file of the record changes. Checking a record reads every
// file of out/ to hash it, which a page that is opened often should not repeat while nothing has changed.
type proofCache struct {
	mu   sync.Mutex
	held map[string]heldProof
}

type heldProof struct {
	state string
	proof *proof
}

func (c *proofCache) get(id, state string) (*proof, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	held, ok := c.held[id]
	if !ok || held.state != state {
		return nil, false
	}
	copied := *held.proof
	return &copied, true
}

func (c *proofCache) put(id, state string, shown *proof) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held == nil {
		c.held = map[string]heldProof{}
	}
	for key := range c.held {
		if len(c.held) < mostProofs {
			break
		}
		delete(c.held, key)
	}
	copied := *shown
	c.held[id] = heldProof{state: state, proof: &copied}
}

// stateOf is a line that changes when a file of the record's folder or of out/ does: each one's name, kind, size and time. It reads
// the names and what they say of the files, not the files.
func stateOf(dir task.Dir) string {
	var state strings.Builder
	for _, folder := range []string{string(dir), dir.Out()} {
		entries, err := os.ReadDir(folder)
		if err != nil {
			fmt.Fprintf(&state, "%s:%v;", folder, err)
			continue
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			fmt.Fprintf(&state, "%s|%v|%d|%d;", entry.Name(), info.Mode(), info.Size(), info.ModTime().UnixNano())
		}
		state.WriteString("/")
	}
	return state.String()
}
