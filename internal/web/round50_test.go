//go:build !windows

package web

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/record"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/harness"
	"github.com/getlatentic/gusto/pkg/task"
)

// recordCarrying makes a record whose task carries the harness "fixture" and returns the folder.
func recordCarrying(t *testing.T, site *site, id string, layout func(carried string)) task.Dir {
	t.Helper()
	site.leave(t, id, leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "one"}})
	dir := task.Dir(filepath.Join(site.index.Root(), id))
	carried := filepath.Join(dir.Path(), "harnesses")
	if err := os.MkdirAll(filepath.Join(carried, "fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	layout(carried)
	configured, found, err := harness.Carrying(dir, "fixture")
	if err != nil || !found {
		t.Fatal(found, err)
	}
	spec, files, _ := record.Of(dir)
	if err := record.Write(dir, record.Manifest{Task: spec, Files: files, Harness: "fixture", HarnessDigest: configured.Digest, Signer: "a-test"}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// A harness carried as a folder: an edit in place of a file inside harnesses/fixture/ changes no entry of harnesses/, so the
// cached proof keeps saying the harness is as it was.
func TestReview50ProofStaleAfterCarriedHarnessFolderEditedInPlace(t *testing.T) {
	site := open(t)
	site.signIn(t)
	var adapter string
	dir := recordCarrying(t, site, "r50a", func(carried string) {
		adapter = filepath.Join(carried, "fixture", harness.AdapterFile)
		put(t, adapter, fmt.Sprintf(fixtureJSON, "echo one"), 0o644)
		put(t, filepath.Join(carried, "fixture", "notes.txt"), "one", 0o644)
	})
	defer func() {
		m, _ := record.Read(dir)
		if len(site.server.checkedProof("r50a", dir, &m).Wrong) == 0 {
			t.Error("control: a fresh check also holds")
		}
	}()
	first := site.ask(t, "GET", "/app/api/jobs/r50a", nil)
	if !contains(first.Body.String(), `"Holds":true`) {
		t.Fatalf("setup: %.400s", first.Body.String())
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(adapter), "notes.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := site.ask(t, "GET", "/app/api/jobs/r50a", nil)
	if !contains(got.Body.String(), `"Holds":false`) {
		t.Errorf("an edited carried harness folder is still shown as holding: %.300s", got.Body.String())
	}
}

// The setup a task carries is part of the harness digest; an edit in place of a file inside setup/ changes no entry of the task
// folder, so the cached proof is stale.
func TestReview50ProofStaleAfterSetupFileEditedInPlace(t *testing.T) {
	site := open(t)
	site.signIn(t)
	var skill string
	dir := recordCarrying(t, site, "r50b", func(carried string) {
		put(t, filepath.Join(carried, "fixture", harness.AdapterFile), fmt.Sprintf(fixtureJSON, "echo one"), 0o644)
	})
	skill = filepath.Join(dir.SetupDir(), "skills", "x", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, skill, "one", 0o644)
	// the manifest must name the digest with the setup in it
	configured, _, err := harness.Carrying(dir, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	spec, files, _ := record.Of(dir)
	if err := record.Write(dir, record.Manifest{Task: spec, Files: files, Harness: "fixture", HarnessDigest: configured.Digest, Signer: "a-test"}); err != nil {
		t.Fatal(err)
	}
	first := site.ask(t, "GET", "/app/api/jobs/r50b", nil)
	if !contains(first.Body.String(), `"Holds":true`) {
		t.Fatalf("setup: %.400s", first.Body.String())
	}
	if err := os.WriteFile(skill, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := site.ask(t, "GET", "/app/api/jobs/r50b", nil)
	if !contains(got.Body.String(), `"Holds":false`) {
		t.Errorf("an edited setup file is still shown as holding: %.300s", got.Body.String())
	}
}

// The comment on xmlWalk.closed says what follows the root is no part of the text, but the readers go on past it: a second root,
// or elements after the first, are read as more of the document.
func TestReview50DocxTextAfterTheRootIsNotTheDocuments(t *testing.T) {
	doc := `<?xml version="1.0"?><w:document xmlns:w="w"><w:body><w:p><w:r><w:t>hello</w:t></w:r></w:p></w:body></w:document>`
	after := `<w:p xmlns:w="w"><w:r><w:t>after the root</w:t></w:r></w:p>`
	read := r49Parts(t, ".docx", map[string]string{"word/document.xml": doc + after})
	for _, part := range read {
		for _, line := range part.Lines {
			if line.Text == "after the root" {
				t.Errorf("a paragraph after the closed root is shown as the document's: %+v", part.Lines)
			}
		}
	}
}

// A blank line of a CRLF patch whose leading space was stripped is "\r" once the patch's own "\n" is taken off, which classify
// does not know for the blank line it is, so it is drawn as a note, takes no line number, and every number after it is one short.
func TestReview50BlankLineOfACRLFPatchIsAContextLine(t *testing.T) {
	p := patchReading{left: 1 << 20}
	for _, line := range []string{"diff --git a/a.txt b/a.txt\r\n", "--- a/a.txt\r\n", "+++ b/a.txt\r\n", "@@ -1,3 +1,3 @@\r\n",
		" one\r\n", "\r\n", "-three\r\n", "+3\r\n"} {
		p.draw([]byte(line))
	}
	lines := p.reader.files[0].Hunks[0].Lines
	if last := lines[len(lines)-1]; last.New != 3 {
		t.Errorf("the added line is numbered %d, not 3: %+v", last.New, lines)
	}
}

// record.sealed reads the signature through task.ReadOut with a cap, and then the manifest it signs with os.ReadFile: a manifest
// left as a pipe is waited on for ever by Attest and SignedBy, and one left as a link is followed.
func TestReview50AttestDoesNotWaitOnAManifestPipe(t *testing.T) {
	root, ring := t.TempDir(), t.TempDir()
	dir := claiming(t, root, "acme-20260927-0100")
	sealWith(t, dir, ring, "acme")
	keyring := keyringAt(t, ring)
	if err := os.Remove(dir.OutFile("manifest.json")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(dir.OutFile("manifest.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { record.SignedBy(dir, keyring); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("record.SignedBy waits on a pipe left as out/manifest.json")
	}
}

// The same read follows a link: a manifest.json that points out of out/ is read, and a signature over that file's bytes is
// attributed to the keyring's signer for a record whose own manifest is not what was signed.
func TestReview50AttestFollowsAManifestLink(t *testing.T) {
	root, ring := t.TempDir(), t.TempDir()
	dir := claiming(t, root, "acme-20260927-0100")
	sealWith(t, dir, ring, "acme")
	keyring := keyringAt(t, ring)
	elsewhere := filepath.Join(t.TempDir(), "manifest.json")
	text, _ := os.ReadFile(dir.OutFile("manifest.json"))
	if err := os.WriteFile(elsewhere, text, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Remove(dir.OutFile("manifest.json"))
	if err := os.Symlink(elsewhere, dir.OutFile("manifest.json")); err != nil {
		t.Fatal(err)
	}
	if got, err := record.Attest(dir, keyring); err == nil {
		t.Errorf("a manifest.json that is a link out of out/ was read and attested: %+v", got)
	}
}

// The job page lists every file of out/ with its hash, so a task that left 30,000 files sends them all, and the page draws a row
// for each, on every load.
func TestReview50JobPageListsEveryFileOfOut(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "r50f", leftBehind{state: tasks.Passed, out: map[string]string{"a.txt": "one"}})
	dir := task.Dir(filepath.Join(site.index.Root(), "r50f"))
	for i := 0; i < 30000; i++ {
		os.WriteFile(dir.OutFile(fmt.Sprintf("file-%06d-xxxxxxxxxxxxxxxxxxxxxxxx.txt", i)), nil, 0o644)
	}
	sign(t, dir, *passed)
	got := site.ask(t, "GET", "/app/api/jobs/r50f", nil)
	if got.Body.Len() > 1<<20 {
		t.Errorf("the job page of a task with 30,000 files in out/ is %d bytes", got.Body.Len())
	}
}
