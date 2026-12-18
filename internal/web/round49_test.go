//go:build !windows

package web

import (
	"fmt"
	"github.com/getlatentic/gusto/internal/record"
	"github.com/getlatentic/gusto/pkg/harness"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// A file rewritten to the same size with its old modification time leaves the state line unchanged, so the page keeps saying the
// record holds.
func TestReview49ProofStaleAfterSameSizeRewriteWithOldTime(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "r49a", leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "one"}})
	dir := task.Dir(filepath.Join(site.index.Root(), "r49a"))
	sign(t, dir, *passed)
	site.ask(t, "GET", "/app/api/jobs/r49a", nil)
	path := dir.OutFile("a.txt")
	info, _ := os.Stat(path)
	if err := os.WriteFile(path, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(path, info.ModTime(), info.ModTime())
	got := site.ask(t, "GET", "/app/api/jobs/r49a", nil)
	if !contains(got.Body.String(), `"Holds":false`) {
		t.Errorf("a changed file is still shown as holding: %.300s", got.Body.String())
	}
}

// A signature that is a pipe is opened by os.ReadFile and the request waits for ever.
func TestReview49SignaturePipeHangsTheJobPage(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "r49b", leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "one"}, check: passed})
	dir := task.Dir(filepath.Join(site.index.Root(), "r49b"))
	if err := syscall.Mkfifo(dir.OutFile("manifest.sig"), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { site.ask(t, "GET", "/app/api/jobs/r49b", nil); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the job page waits on a pipe left as out/manifest.sig")
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// A manifest of 60 MiB is decoded whole and every entry is sent to the browser on each load of the page.
func TestReview49BigManifestIsDecodedAndSentWhole(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "r49c", leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "one"}, check: passed})
	dir := task.Dir(filepath.Join(site.index.Root(), "r49c"))
	f, _ := os.Create(dir.OutFile("manifest.json"))
	f.WriteString(`{"version":1,"files":[`)
	entry := `{"name":"` + string(make([]byte, 0)) + `file-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx","sha256":""},`
	for n := 0; n < (60<<20)/len(entry); n++ {
		f.WriteString(entry)
	}
	f.WriteString(`{"name":"z","sha256":""}]}`)
	f.Close()
	start := time.Now()
	got := site.ask(t, "GET", "/app/api/jobs/r49c", nil)
	t.Logf("took %v, body %d bytes", time.Since(start), got.Body.Len())
	if got.Body.Len() > 4<<20 {
		t.Errorf("the job page sends %d bytes for a 60 MiB manifest", got.Body.Len())
	}
}

// A line of a file that uses CRLF reaches the comment form with its carriage return, and oneLine then quotes the whole line as a Go string.
func TestReview49CommentOnCRLFLineIsQuotedAsGoString(t *testing.T) {
	var read diffReader
	p := patchReading{left: 1 << 20}
	for _, line := range []string{"diff --git a/a.txt b/a.txt\n", "--- a/a.txt\n", "+++ b/a.txt\n", "@@ -0,0 +1 @@\n", "+hello\r\n"} {
		p.draw([]byte(line))
	}
	_ = read
	text := p.reader.files[0].Hunks[0].Lines[0].Text
	got := lineComment{file: "a.txt", quote: text, line: 1, words: "why?"}.message()
	if !contains(got, "\n> hello\n") {
		t.Errorf("the quoted line is not the line: %q", got)
	}
}

// A patch written with CRLF line endings: the binary marker and the file name keep the carriage return.
func TestReview49CRLFPatchKeepsCarriageReturnInNames(t *testing.T) {
	p := patchReading{left: 1 << 20}
	for _, line := range []string{"diff --git a/a.txt b/a.txt\r\n", "--- a/a.txt\r\n", "+++ b/a.txt\r\n", "@@ -1 +1 @@\r\n", "-a\r\n", "+b\r\n"} {
		p.draw([]byte(line))
	}
	if name := p.reader.files[0].Name; name != "a.txt" {
		t.Errorf("name %q", name)
	}
}

// The state line lists the task folder's entries, so an edit in place of a file inside harnesses/ changes nothing in it and the
// cached proof keeps saying the harness is as it was.
func TestReview49ProofStaleAfterCarriedHarnessEditedInPlace(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "r49d", leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "one"}})
	dir := task.Dir(filepath.Join(site.index.Root(), "r49d"))
	carried := filepath.Join(dir.Path(), "harnesses")
	if err := os.MkdirAll(carried, 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(carried, "fixture.json"), fmt.Sprintf(fixtureJSON, "echo one"), 0o644)
	configured, found, err := harness.Carrying(dir, "fixture")
	if err != nil || !found {
		t.Fatal(found, err)
	}
	spec, files, _ := record.Of(dir)
	if err := record.Write(dir, record.Manifest{Task: spec, Files: files, Harness: "fixture", HarnessDigest: configured.Digest, Signer: "a-test"}); err != nil {
		t.Fatal(err)
	}
	first := site.ask(t, "GET", "/app/api/jobs/r49d", nil)
	if !contains(first.Body.String(), `"Holds":true`) {
		t.Fatalf("setup: %.400s", first.Body.String())
	}
	info, _ := os.Stat(carried)
	put(t, filepath.Join(carried, "fixture.json"), fmt.Sprintf(fixtureJSON, "echo two"), 0o644)
	os.Chtimes(carried, info.ModTime(), info.ModTime())
	got := site.ask(t, "GET", "/app/api/jobs/r49d", nil)
	if !contains(got.Body.String(), `"Holds":false`) {
		t.Errorf("an edited harness is still shown as holding: %.300s", got.Body.String())
	}
}

// The cache keeps each record's whole state line, which is about 50 bytes for every file of out/, for up to 512 records.
func TestReview49ProofCacheKeepsStateLineWholeNotADigest(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "r49e", leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "one"}})
	dir := task.Dir(filepath.Join(site.index.Root(), "r49e"))
	for i := 0; i < 5000; i++ {
		os.WriteFile(dir.OutFile(fmt.Sprintf("file-%06d.txt", i)), nil, 0o644)
	}
	sign(t, dir, *passed)
	site.ask(t, "GET", "/app/api/jobs/r49e", nil)
	site.server.proofs.mu.Lock()
	held := len(site.server.proofs.held["r49e"].state)
	site.server.proofs.mu.Unlock()
	if held > 64<<10 {
		t.Errorf("the cache keeps %d bytes of state for one record with 5000 files in out/", held)
	}
}
