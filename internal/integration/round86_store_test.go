package integration_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/integration"
)

// A folder in the store that holds no integration.json (an import that stopped between making the folder and writing the file)
// must not make every integration unavailable.
func TestReview86StrayFolderDoesNotBreakList(t *testing.T) {
	root := t.TempDir()
	store, err := integration.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "half-imported", "versions", "abc", "plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := store.List(); err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := store.Active(); err != nil {
		t.Fatalf("Active: %v", err)
	}
}
