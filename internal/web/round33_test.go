package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// The listing a person's computer syncs from leaves out git's own directory under every spelling the viewer, the download and the
// sync write refuse, and the pointer file a worktree or submodule keeps as .git, which the download refuses too.
func TestFolderListingLeavesOutGitInOtherCase(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{"ok.txt": "x", ".GIT/config": "[remote]", "sub/.Git/HEAD": "ref", "other/.git": "gitdir: ../x"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := folderFiles(root)
	for _, file := range files {
		if _, ok := resolveInFolder(root, "/"+file.Path); !ok {
			t.Errorf("the listing names %s, which the download refuses to give", file.Path)
		}
		if strings.Contains(strings.ToLower(file.Path), ".git") {
			t.Errorf("the listing names %s", file.Path)
		}
	}
}

// The explorer, and the folder it makes, stay out of git's own directory as the viewer and the sync do: it is named by a path or by
// a link to it, and neither lists what is in it or makes a folder in it.
func TestExplorerStaysOutOfGitDirectory(t *testing.T) {
	site, id, folder := viewerSite(t)
	if err := os.MkdirAll(filepath.Join(folder, ".git", "refs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, ".git", "config"), []byte("[core]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".git", filepath.Join(folder, "innocent")); err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{id + "/.git", id + "/.git/refs", id + "/innocent"} {
		answer := site.ask(t, "GET", "/chat/folders?at="+url.QueryEscape(at), nil)
		if answer.Code == http.StatusOK {
			t.Errorf("the explorer lists %s: %s", at, strings.TrimSpace(answer.Body.String()))
		}
		made := site.ask(t, "POST", "/chat/folders", url.Values{"at": {at}, "name": {"planted"}})
		if made.Code == http.StatusOK {
			t.Errorf("a folder is made in %s", at)
		}
	}
	if _, err := os.Stat(filepath.Join(folder, ".git", "planted")); err == nil {
		t.Error("planted exists inside .git")
	}
}

// What the viewer reads of a document is bounded as what it reads of a text file is: a small zip can hold 8 MB of paragraphs a part,
// and a deck of 600 parts, none of which is cut to what a page draws.
func TestOfficeViewerCutsWhatItReadsToWhatAPageDraws(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.docx")
	body := `<w:document xmlns:w="w"><w:body>` + strings.Repeat(`<w:p><w:t>x</w:t></w:p>`, 300000) + `</w:body></w:document>`
	zipOf(t, path, map[string]string{"word/document.xml": body})
	parts, ok := readOffice(resolvedPath(t, path), ".docx")
	if !ok {
		t.Fatal("not read")
	}
	text, _ := json.Marshal(parts)
	if len(text) > 4*mostShown {
		t.Errorf("a document of %d paragraphs reaches the page as %d bytes of data; a text file is cut at %d", len(parts[0].Lines), len(text), mostShown)
	}
}

// A step named by a tool that begins with a letter written in more than one byte is named with that letter whole, so the step list
// holds only text.
func TestAStepNamedByAToolBeginningWithAWideLetterIsText(t *testing.T) {
	for _, tool := range []string{"écrire_fichier", "mcp__épicerie__chercher"} {
		shown := describe(ran{Tool: tool, Input: []byte(`{}`)})
		if !utf8.ValidString(shown.What) || !utf8.ValidString(shown.Detail) {
			t.Errorf("the step for %q is %q, %q", tool, shown.What, shown.Detail)
		}
	}
}

// A step is a line of a list: a tool named by a megabyte of text does not reach the page as one, however many steps there are.
func TestAStepOfAVeryLongToolNameIsCutToALine(t *testing.T) {
	long := strings.Repeat("a", 1<<20)
	dir := dirWith(t, map[string]string{"commands.jsonl": `{"tool":"` + long + `","input":{}}` + "\n" + `{"tool":"mcp__` + long + `__` + long + `","input":{}}` + "\n"})
	for _, each := range stepsOf(dir) {
		if len(each.What)+len(each.Detail) > 1024 {
			t.Errorf("a step is %d bytes long", len(each.What)+len(each.Detail))
		}
	}
}
