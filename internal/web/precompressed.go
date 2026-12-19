package web

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// compressedFiles answers a request for one of the binary's own files with a compressed copy when the client can read one, and
// with the file as it is otherwise. A copy the build wrote beside the file (web/build/precompress.ts) is served as it is: the
// app's built files carry a brotli and a gzip copy each. A file that has no gzip copy, as the vendored files under static/ have
// not, is gzipped the first time it is asked for and kept, since a file in the binary never changes while it runs.
type compressedFiles struct {
	files fs.FS
	plain http.Handler
	// gzipped holds, for each file asked for, a func that gzips it once.
	gzipped sync.Map
}

// precompressed wraps the handler that serves files from an fs.FS, named there by the request's path, with their compressed copies.
func precompressed(files fs.FS, plain http.Handler) http.Handler {
	return &compressedFiles{files: files, plain: plain}
}

// suffixes is the name a coding's copy has beside its file.
var suffixes = map[string]string{brotliCoding: ".br", gzipCoding: ".gz"}

// textKinds are the files that compress, by their extension, the same ones the build compresses: fonts, images and video are
// compressed already, and an SVG is the one image that is text.
var textKinds = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".html": true, ".json": true, ".svg": true, ".txt": true, ".map": true, ".md": true,
}

// leastWorthCompressing is the size below which a compressed copy saves less than the response's own headers weigh.
const leastWorthCompressing = 1024

func (c *compressedFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if !textKinds[path.Ext(name)] || !isFile(c.files, name) {
		c.plain.ServeHTTP(w, r)
		return
	}
	varyByEncoding(w.Header())
	coding, body := c.encoded(r, name)
	if coding == "" {
		c.plain.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Content-Encoding", coding)
	// ServeContent leaves the length out once an encoding is set, for a handler that encodes as it writes; this copy is whole,
	// so its length is known, and a range answer sets its own over it.
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	// ServeContent names the type from the file's own extension, and answers HEAD, ranges and conditional requests.
	http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(body))
}

// encoded is the coding the response goes out in and its bytes, or "" when the file goes as it is.
func (c *compressedFiles) encoded(r *http.Request, name string) (string, []byte) {
	for _, coding := range []string{brotliCoding, gzipCoding} {
		if !accepts(r, coding) {
			continue
		}
		if body := c.copyOf(name, coding); body != nil {
			return coding, body
		}
	}
	return "", nil
}

// copyOf is a file's copy in a coding: the one the build wrote, or for gzip one made here. A file with no copy worth sending has nil.
func (c *compressedFiles) copyOf(name, coding string) []byte {
	if body, err := fs.ReadFile(c.files, name+suffixes[coding]); err == nil {
		return body
	}
	if coding != gzipCoding {
		return nil
	}
	once, _ := c.gzipped.LoadOrStore(name, sync.OnceValue(func() []byte { return gzipFile(c.files, name) }))
	return once.(func() []byte)()
}

// gzipFile is a file gzipped, or nil when it is too small to be worth it, cannot be read, or would come out no smaller.
func gzipFile(files fs.FS, name string) []byte {
	text, err := fs.ReadFile(files, name)
	if err != nil || len(text) < leastWorthCompressing {
		return nil
	}
	var packed bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	_, _ = writer.Write(text)
	if writer.Close() != nil || packed.Len() >= len(text) {
		return nil
	}
	return packed.Bytes()
}

// isFile says whether a name is a file in an fs.FS, and not a directory or nothing at all.
func isFile(files fs.FS, name string) bool {
	info, err := fs.Stat(files, name)
	return err == nil && info.Mode().IsRegular()
}
