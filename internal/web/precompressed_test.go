package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var script = strings.Repeat("export const greeting = 'hello';\n", 200)

// builtFiles is a build's files: a script with the copies the build writes beside it, a stylesheet with none, a small script,
// and a font.
func builtFiles() fstest.MapFS {
	return fstest.MapFS{
		"app.js":     {Data: []byte(script)},
		"app.js.br":  {Data: []byte("brotli copy")},
		"app.js.gz":  {Data: []byte("gzip copy")},
		"app.css":    {Data: []byte(strings.Repeat(".row { display: flex; }\n", 200))},
		"tiny.js":    {Data: []byte("1")},
		"face.woff2": {Data: bytes.Repeat([]byte{7}, 4096)},
	}
}

func fetch(t *testing.T, files fstest.MapFS, method, path, encodings string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("Accept-Encoding", encodings)
	w := httptest.NewRecorder()
	precompressed(files, http.FileServerFS(files)).ServeHTTP(w, r)
	return w
}

// A browser that reads brotli is given the build's brotli copy, one that reads only gzip its gzip copy, and either is told the
// file's own type and that the answer varies by what it accepts.
func TestABuiltFileGoesOutInTheCopyTheBrowserReads(t *testing.T) {
	for encodings, want := range map[string]string{"gzip, br": "brotli copy", "gzip": "gzip copy"} {
		w := fetch(t, builtFiles(), http.MethodGet, "/app.js", encodings)
		if w.Body.String() != want {
			t.Errorf("accepting %q got %q, want %q", encodings, w.Body.String(), want)
		}
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
			t.Errorf("accepting %q the type is %q", encodings, got)
		}
		if w.Header().Get("Vary") != "Accept-Encoding" {
			t.Errorf("accepting %q Vary is %q", encodings, w.Header().Get("Vary"))
		}
	}
}

// A browser that reads neither gets the file as it is.
func TestABrowserThatReadsNoCodingGetsTheFileAsItIs(t *testing.T) {
	w := fetch(t, builtFiles(), http.MethodGet, "/app.js", "")
	if w.Header().Get("Content-Encoding") != "" || w.Body.String() != script {
		t.Errorf("got Content-Encoding %q and %d bytes", w.Header().Get("Content-Encoding"), w.Body.Len())
	}
	if w.Header().Get("Vary") != "Accept-Encoding" {
		t.Errorf("Vary is %q", w.Header().Get("Vary"))
	}
}

// A text file the build left no copy of is gzipped here, and the gzip reads back as the file.
func TestAFileWithNoCopyIsGzippedHere(t *testing.T) {
	files := builtFiles()
	w := fetch(t, files, http.MethodGet, "/app.css", "br, gzip")
	if w.Header().Get("Content-Encoding") != gzipCoding {
		t.Fatalf("Content-Encoding is %q, want gzip", w.Header().Get("Content-Encoding"))
	}
	reader, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(reader)
	if !bytes.Equal(text, files["app.css"].Data) {
		t.Error("the gzip does not read back as the stylesheet")
	}
	if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Errorf("the type is %q", got)
	}
}

// A file too small to gain, a file compressed already, and a file that is not there are all answered as the file server answers.
func TestWhatDoesNotGainIsLeftToTheFileServer(t *testing.T) {
	for path, status := range map[string]int{"/tiny.js": http.StatusOK, "/face.woff2": http.StatusOK, "/gone.js": http.StatusNotFound} {
		w := fetch(t, builtFiles(), http.MethodGet, path, "br, gzip")
		if w.Code != status || w.Header().Get("Content-Encoding") != "" {
			t.Errorf("%s answered %d with Content-Encoding %q", path, w.Code, w.Header().Get("Content-Encoding"))
		}
	}
}

// HEAD and a range are answered for the compressed copy, as they are for the file.
func TestHeadAndRangesAreAnsweredForTheCopy(t *testing.T) {
	w := fetch(t, builtFiles(), http.MethodHead, "/app.js", "br")
	if w.Body.Len() != 0 || w.Header().Get("Content-Length") != "11" {
		t.Errorf("HEAD gave %d bytes and Content-Length %q", w.Body.Len(), w.Header().Get("Content-Length"))
	}
	r := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	r.Header.Set("Accept-Encoding", "br")
	r.Header.Set("Range", "bytes=0-5")
	ranged := httptest.NewRecorder()
	files := builtFiles()
	precompressed(files, http.FileServerFS(files)).ServeHTTP(ranged, r)
	if ranged.Code != http.StatusPartialContent || ranged.Body.String() != "brotli" {
		t.Errorf("a range gave %d %q", ranged.Code, ranged.Body.String())
	}
}

// The server's vendored files and the app's built files both go out compressed, the vendored ones under their own /static path.
func TestTheServersOwnFilesGoOutCompressed(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/static/theme.css", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	serveStatic().ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != gzipCoding {
		t.Errorf("/static/theme.css answered %d with Content-Encoding %q", w.Code, w.Header().Get("Content-Encoding"))
	}
}
