package web

import "sync"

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
	if state == "" {
		return nil, false
	}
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
	if state == "" {
		return
	}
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
