package web

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// gzipJSON gzips every JSON answer for a client that reads gzip. A page's data is JSON that repeats its own keys row after row,
// so it packs to a fraction of itself, and it is the one thing a page waits on after its files, which are compressed already.
// Only JSON is touched: the app's files are compressed by the handler that serves them (precompressed.go), and a stream must reach
// the browser line by line rather than wait on a compressor's buffer.
func gzipJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		packing := &gzipWriter{ResponseWriter: w, readsGzip: r.Method != http.MethodHead && accepts(r, gzipCoding)}
		defer packing.close()
		next.ServeHTTP(packing, r)
	})
}

// gzippers are kept between answers, since each holds a few hundred kilobytes of tables that are slow to make.
var gzippers = sync.Pool{New: func() any {
	writer, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
	return writer
}}

// gzipWriter decides, when the handler writes its status, whether the answer is JSON worth packing, and from then on writes
// through a gzip writer or straight to the client.
type gzipWriter struct {
	http.ResponseWriter
	// readsGzip is whether the client can be sent gzip at all; every JSON answer still says it varies by that.
	readsGzip bool
	packer    *gzip.Writer
	decided   bool
}

func (g *gzipWriter) WriteHeader(status int) {
	if status < http.StatusOK && status != http.StatusSwitchingProtocols {
		// An informational answer, such as 103 Early Hints, comes before the real one and decides nothing.
		g.ResponseWriter.WriteHeader(status)
		return
	}
	if g.decided {
		return
	}
	g.decided = true
	h := g.Header()
	if isJSON(h) {
		varyByEncoding(h)
	}
	if g.readsGzip && worthPacking(h, status) {
		h.Del("Content-Length")
		h.Set("Content-Encoding", gzipCoding)
		g.packer = gzippers.Get().(*gzip.Writer)
		g.packer.Reset(g.ResponseWriter)
	}
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipWriter) Write(body []byte) (int, error) {
	if !g.decided {
		g.WriteHeader(http.StatusOK)
	}
	if g.packer == nil {
		return g.ResponseWriter.Write(body)
	}
	return g.packer.Write(body)
}

// Flush sends what the gzip writer holds, then asks the connection to send it on.
func (g *gzipWriter) Flush() {
	if g.packer != nil {
		_ = g.packer.Flush()
	}
	_ = http.NewResponseController(g.ResponseWriter).Flush()
}

// Unwrap lets a handler reach the connection's own controls, such as the write deadline a stream sets.
func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// close ends the gzip stream and gives its writer back for the next answer.
func (g *gzipWriter) close() {
	if g.packer == nil {
		return
	}
	_ = g.packer.Close()
	g.packer.Reset(io.Discard)
	gzippers.Put(g.packer)
	g.packer = nil
}

// worthPacking says whether an answer is JSON with a body, not packed already, and not known to be too small to gain from it.
func worthPacking(h http.Header, status int) bool {
	if !isJSON(h) || h.Get("Content-Encoding") != "" || !bodyAllowed(status) {
		return false
	}
	length, err := strconv.Atoi(h.Get("Content-Length"))
	return err != nil || length >= leastWorthCompressing
}

// isJSON says whether an answer's type is JSON, as application/json or a type built on it such as application/problem+json.
func isJSON(h http.Header) bool {
	kind, _, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		return false
	}
	return kind == "application/json" || strings.HasSuffix(kind, "+json")
}

// bodyAllowed says whether a status carries a body at all (RFC 9110, section 6.4.1).
func bodyAllowed(status int) bool {
	return status >= http.StatusOK && status != http.StatusNoContent && status != http.StatusNotModified
}
