package audit

import (
	"strings"
	"testing"
)

// git quotes a name with a non-ASCII byte in its header ("a/caf\303\251" "b/caf\303\251"); the export must still list the file.
func TestChangedFilesNamesAFileGitQuoted(t *testing.T) {
	patch := "diff --git \"a/caf\\303\\251.txt\" \"b/caf\\303\\251.txt\"\nindex 1..2 100644\n--- \"a/caf\\303\\251.txt\"\n+++ \"b/caf\\303\\251.txt\"\n@@ -1 +1 @@\n-a\n+b\n"
	files, err := changedFiles(strings.NewReader(patch))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("files = %q: the changed file is not listed", files)
	}
}

// Patterns are "replaced wherever they match text": a JSON file with text after its first value is still scanned to its end.
func TestPatternsReachTextAfterTheFirstJSONValue(t *testing.T) {
	scrub := scrubberFor(Redact{Patterns: []Pattern{{Name: "key", Match: `sk-[a-z0-9]+`}}})
	for name, text := range map[string]string{
		"out/a.json":  "{\"a\":\"ok\"}\n{\"token\":\"sk-abc123\"}\n",
		"out/b.jsonl": "{\"a\":\"ok\"} sk-abc123\n",
	} {
		got, _ := scrub.file(name, []byte(text))
		if strings.Contains(string(got), "sk-abc123") {
			t.Errorf("%s still holds the secret: %q", name, got)
		}
	}
}
