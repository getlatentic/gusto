package web

import (
	"net/http"
	"time"
)

// liveGap is the least time between two words to one page, so a busy proxy, which writes several batches a second,
// has an open log read the index again at most once a second. Writes in the gap merge into the next word.
var liveGap = time.Second

// usageLive tells an open request log, as server-sent events, each time new calls were written, so it reads its page
// again with its own filter. Only a reader of everyone's calls hears it: when calls are made says something of
// whoever made them.
func (s *Server) usageLive(w http.ResponseWriter, r *http.Request) {
	if person, allowed := s.usageScope(r); !allowed || person != "" || s.usage.feed == nil {
		http.NotFound(w, r)
		return
	}
	if _, streams := w.(http.Flusher); !streams {
		http.Error(w, "this connection cannot stream", http.StatusInternalServerError)
		return
	}
	heard, stop, ok := s.usage.feed.Listen()
	if !ok {
		http.Error(w, "too many pages are following the log; try again later", http.StatusServiceUnavailable)
		return
	}
	defer stop()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	stream := &feed{to: w, control: http.NewResponseController(w)}
	stream.send("event: ready\ndata: {}\n\n")
	stream.flush()
	stream.follow(r, heard)
}

// follow sends a word for each write it hears, no closer together than liveGap, and keeps a quiet connection open, until
// the reader leaves or stops reading.
func (f *feed) follow(r *http.Request, heard <-chan struct{}) {
	quiet := time.NewTicker(keepAlive)
	defer quiet.Stop()
	for !f.gone {
		select {
		case <-r.Context().Done():
			return
		case <-quiet.C:
			f.send(": keep-alive\n\n")
		case <-heard:
			f.send("event: written\ndata: {}\n\n")
			f.flush()
			if !pause(r, liveGap) {
				return
			}
			continue
		}
		f.flush()
	}
}

// pause waits, and says false when the request ended first.
func pause(r *http.Request, gap time.Duration) bool {
	wait := time.NewTimer(gap)
	defer wait.Stop()
	select {
	case <-r.Context().Done():
		return false
	case <-wait.C:
		return true
	}
}
