package usage

import "sync"

// mostListeners caps the pages that can follow the index at once. Each holds one channel and one open connection,
// and a listener past the cap is turned away rather than let grow without end.
const mostListeners = 512

// Feed tells whoever listens that new calls were written to the index. It carries no rows: a listener reads the
// index again with its own filter and its own rights, so what it is told can never show it a call it may not see.
// A listener that has not taken the last word is not told twice: the words merge, and nobody waits on a listener.
type Feed struct {
	mu        sync.Mutex
	listeners map[chan struct{}]struct{}
}

// NewFeed makes a feed with nobody listening.
func NewFeed() *Feed {
	return &Feed{listeners: map[chan struct{}]struct{}{}}
}

// Listen gives a channel that receives a value after each write, and the function that stops it. It is false when
// as many are listening as the feed allows.
func (f *Feed) Listen() (<-chan struct{}, func(), bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.listeners) >= mostListeners {
		return nil, nil, false
	}
	heard := make(chan struct{}, 1)
	f.listeners[heard] = struct{}{}
	var once sync.Once
	stop := func() {
		once.Do(func() {
			f.mu.Lock()
			delete(f.listeners, heard)
			f.mu.Unlock()
		})
	}
	return heard, stop, true
}

// Tell wakes every listener that is not already due to wake.
func (f *Feed) Tell() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for heard := range f.listeners {
		select {
		case heard <- struct{}{}:
		default:
		}
	}
}
