package web

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// rows is a page's data the size a list page sends, keys repeated row after row.
func rows() []map[string]string {
	list := make([]map[string]string, 200)
	for i := range list {
		list[i] = map[string]string{"id": "task-000", "state": "running", "brief": "make the build faster"}
	}
	return list
}

func answer(handler http.HandlerFunc, method, encodings string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/app/api/tasks", nil)
	if encodings != "" {
		r.Header.Set("Accept-Encoding", encodings)
	}
	w := httptest.NewRecorder()
	gzipJSON(handler).ServeHTTP(w, r)
	return w
}

func jsonAnswer(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rows())
}

// A page's data goes out gzipped to a client that reads gzip, and reads back as the data.
func TestJSONIsGzippedForAClientThatReadsIt(t *testing.T) {
	w := answer(jsonAnswer, http.MethodGet, "gzip, br")
	if w.Header().Get("Content-Encoding") != gzipCoding || w.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("Content-Encoding %q, Vary %q", w.Header().Get("Content-Encoding"), w.Header().Get("Vary"))
	}
	reader, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.NewDecoder(reader).Decode(&got); err != nil || len(got) != len(rows()) {
		t.Errorf("the gzip read back as %d rows, %v", len(got), err)
	}
}

// A client that does not read gzip, and a HEAD, get the JSON as it is, still told that it varies by what was accepted.
func TestJSONGoesAsItIsToAClientThatDoesNotReadGzip(t *testing.T) {
	for _, encodings := range []string{"", "br", "gzip;q=0"} {
		w := answer(jsonAnswer, http.MethodGet, encodings)
		if w.Header().Get("Content-Encoding") != "" || !json.Valid(w.Body.Bytes()) {
			t.Errorf("accepting %q got Content-Encoding %q", encodings, w.Header().Get("Content-Encoding"))
		}
		if w.Header().Get("Vary") != "Accept-Encoding" {
			t.Errorf("accepting %q Vary is %q", encodings, w.Header().Get("Vary"))
		}
	}
	if w := answer(jsonAnswer, http.MethodHead, "gzip"); w.Header().Get("Content-Encoding") != "" {
		t.Error("a HEAD was told its answer is gzipped")
	}
}

// Only JSON is packed: a page, a stream, an answer packed already, an answer known to be small, and one with no body go as they are.
func TestOnlyJSONWithABodyIsGzipped(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"a page": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, strings.Repeat("<p>hello</p>", 500))
		},
		"a stream": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, strings.Repeat("data: x\n\n", 500))
		},
		"packed already": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Encoding", "br")
			_, _ = io.WriteString(w, "brotli bytes")
		},
		"small": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "2")
			_, _ = io.WriteString(w, "{}")
		},
		"no body": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNoContent)
		},
	}
	for name, handler := range cases {
		w := answer(handler, http.MethodGet, "gzip")
		if got := w.Header().Get("Content-Encoding"); got == gzipCoding {
			t.Errorf("%s was gzipped", name)
		}
	}
}

// A type built on JSON, as a problem report, is JSON too.
func TestATypeBuiltOnJSONIsJSON(t *testing.T) {
	for kind, want := range map[string]bool{
		"application/json": true, "application/json; charset=utf-8": true, "application/problem+json": true,
		"text/plain": false, "": false, "application/jsonl": false,
	} {
		if got := isJSON(http.Header{"Content-Type": {kind}}); got != want {
			t.Errorf("%q is JSON: %v, want %v", kind, got, want)
		}
	}
}

// What a handler flushes reaches the client then, as a whole gzip block it can read up to there.
func TestAFlushSendsWhatWasWritten(t *testing.T) {
	flushed := 0
	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"a":1}`)
		http.NewResponseController(w).Flush()
		flushed = w.(*gzipWriter).ResponseWriter.(*httptest.ResponseRecorder).Body.Len()
	}
	answer(handler, http.MethodGet, "gzip")
	if flushed == 0 {
		t.Error("nothing reached the client at the flush")
	}
}

// The server's own handler passes its answers through it: a page's data goes out gzipped, and a page's HTML does not.
func TestTheServerGzipsItsPageDataAndNotItsPages(t *testing.T) {
	here := open(t)
	here.signIn(t)
	ask := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Accept-Encoding", "gzip, br")
		r.AddCookie(here.cookie)
		w := httptest.NewRecorder()
		here.handler.ServeHTTP(w, r)
		return w
	}
	data := ask("/app/api/shell")
	if data.Code != http.StatusOK || data.Header().Get("Content-Encoding") != gzipCoding {
		t.Fatalf("/app/api/shell answered %d with Content-Encoding %q", data.Code, data.Header().Get("Content-Encoding"))
	}
	reader, err := gzip.NewReader(data.Body)
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := io.ReadAll(reader); !json.Valid(text) {
		t.Errorf("the gzip does not read back as JSON: %q", text)
	}
	if page := ask("/"); page.Header().Get("Content-Encoding") != "" {
		t.Errorf("a page went out with Content-Encoding %q", page.Header().Get("Content-Encoding"))
	}
}
