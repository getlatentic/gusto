package web

import (
	"context"
	"net/http"
	"sync"
)

// shutting is closed once the server begins to shut down. A stream stays open as long as its reader does, so the server's
// shutdown, which waits for every request to end, would otherwise wait out its whole time limit for one open page.
type shutting struct {
	made, shut sync.Once
	ch         chan struct{}
}

func (s *shutting) done() <-chan struct{} {
	s.made.Do(func() { s.ch = make(chan struct{}) })
	return s.ch
}

func (s *shutting) begin() {
	s.done()
	s.shut.Do(func() { close(s.ch) })
}

// streamContext ends when the request does or when the server begins to shut down, for a handler that streams until then.
func (s *Server) streamContext(r *http.Request) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(r.Context())
	go func() {
		select {
		case <-s.shutting.done():
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}
