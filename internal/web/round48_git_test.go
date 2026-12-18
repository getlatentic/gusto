package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/pkg/task"
)

func review48Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.quotepath=on"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// The names a summary gives are the paths git says the patch changed, for any name a file can have.
func TestSummaryNamesAgreeWithGit(t *testing.T) {
	repo := t.TempDir()
	review48Git(t, repo, "init", "-q")
	names := []string{"a b", `a"b`, "tab\there", "ünï.txt", "日本.txt", "-dash", " lead", "trail ", "x b/y", `a\b`, "n\nl", "dir with space/f g", "a b/c", "plain", "mode.sh", "gone", "ren from", "über old"}
	for _, n := range names {
		p := filepath.Join(repo, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("one\ntwo\nthree\nfour\nfive\nsix\n"), 0o644); err != nil {
			t.Skip(err)
		}
	}
	review48Git(t, repo, "add", "-A")
	review48Git(t, repo, "commit", "-qm", "one")
	start := strings.TrimSpace(review48Git(t, repo, "rev-parse", "HEAD^{tree}"))
	for _, n := range names {
		p := filepath.Join(repo, n)
		switch n {
		case "gone":
			os.Remove(p)
		case "mode.sh":
			os.Chmod(p, 0o755)
		case "ren from":
			os.Rename(p, filepath.Join(repo, "ren to \"q\""))
		case "über old":
			os.Rename(p, filepath.Join(repo, "über new"))
		default:
			os.WriteFile(p, []byte("one\ntwo\nthree\nFOUR\nfive\nsix\n"), 0o644)
		}
	}
	os.WriteFile(filepath.Join(repo, "empty file"), nil, 0o644)
	os.Symlink("plain", filepath.Join(repo, "a link"))
	review48Git(t, repo, "add", "-A")
	end := strings.TrimSpace(review48Git(t, repo, "write-tree"))
	patch := review48Git(t, repo, "diff", "--binary", start, end)
	task_ := task.Dir(t.TempDir())
	os.MkdirAll(task_.Out(), 0o755)
	os.WriteFile(task_.OutFile("diff.patch"), []byte(patch), 0o644)
	got := summarizePatch(task_, "diff.patch")
	want := strings.Split(strings.TrimRight(review48Git(t, repo, "diff", "--name-only", "-z", start, end), "\x00"), "\x00")
	sort.Strings(want)
	have := append([]string{}, got.Names...)
	sort.Strings(have)
	if strings.Join(want, "|") != strings.Join(have, "|") {
		t.Errorf("git says\n%q\nsummary says\n%q\nsources %q\npatch:\n%s", want, have, got.Sources, patch)
	}
}

// Every line of a parsed hunk is the line git numbered it as, on each side, whatever the lines say.
func TestHunkNumbersAgreeWithFiles(t *testing.T) {
	repo := t.TempDir()
	review48Git(t, repo, "init", "-q")
	pool := []string{"", "diff --git a/x b/x", "@@ -1,2 +1,2 @@", "--- a/x", "+++ b/x", "-minus", "+plus", " space", "\\ No newline at end of file", "index 1..2", "Binary files a and b differ", "GIT binary patch", "rename to z", "x\ry", "\tTab", "same", "same", "same"}
	seed := uint32(7)
	next := func(n int) int { seed = seed*1664525 + 1013904223; return int(seed>>8) % n }
	for round := 0; round < 60; round++ {
		build := func() (string, []string) {
			var lines []string
			for i := 0; i < 5+next(40); i++ {
				lines = append(lines, pool[next(len(pool))])
			}
			text := strings.Join(lines, "\n")
			if next(2) == 0 {
				text += "\n"
			}
			return text, strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		}
		before, oldLines := build()
		after, newLines := build()
		os.WriteFile(filepath.Join(repo, "x"), []byte(before), 0o644)
		review48Git(t, repo, "add", "-A")
		a := strings.TrimSpace(review48Git(t, repo, "write-tree"))
		os.WriteFile(filepath.Join(repo, "x"), []byte(after), 0o644)
		review48Git(t, repo, "add", "-A")
		b := strings.TrimSpace(review48Git(t, repo, "write-tree"))
		patch := review48Git(t, repo, "diff", "--binary", a, b)
		files := parseDiff(patch)
		if patch == "" {
			continue
		}
		if len(files) != 1 {
			t.Fatalf("round %d: %d files for\n%s", round, len(files), patch)
		}
		for _, h := range files[0].Hunks {
			for _, l := range h.Lines {
				switch l.Kind {
				case addedLine:
					if l.New < 1 || l.New > len(newLines) || newLines[l.New-1] != l.Text {
						t.Fatalf("round %d: added %+v is not new line %d\nbefore %q\nafter %q\npatch:\n%s", round, l, l.New, before, after, patch)
					}
				case removedLine:
					if l.Old < 1 || l.Old > len(oldLines) || oldLines[l.Old-1] != l.Text {
						t.Fatalf("round %d: removed %+v is not old line %d\nbefore %q\nafter %q\npatch:\n%s", round, l, l.Old, before, after, patch)
					}
				case contextLine:
					if l.New < 1 || l.New > len(newLines) || newLines[l.New-1] != l.Text || oldLines[l.Old-1] != l.Text {
						t.Fatalf("round %d: context %+v\nbefore %q\nafter %q\npatch:\n%s", round, l, before, after, patch)
					}
				}
			}
		}
	}
}

// A file that changed only in its line endings is drawn as lines that read the same: the carriage return git writes at the end of a
// line of the file is taken off, as if it were the patch's own line ending.
func TestLineEndingChangeIsVisible(t *testing.T) {
	dir := task.Dir(t.TempDir())
	os.MkdirAll(dir.Out(), 0o755)
	patch := "diff --git a/f b/f\nindex 1..2 100644\n--- a/f\n+++ b/f\n@@ -1,2 +1,2 @@\n-foo\r\n-bar\r\n+foo\n+bar\n"
	os.WriteFile(dir.OutFile("diff.patch"), []byte(patch), 0o644)
	view, ok := readPatch(dir, "id", "diff.patch")
	if !ok || len(view.Files) != 1 || len(view.Files[0].Hunks) != 1 {
		t.Fatalf("view=%+v", view)
	}
	lines := view.Files[0].Hunks[0].Lines
	if lines[0].Text == lines[2].Text {
		t.Errorf("removed %q and added %q read the same", lines[0].Text, lines[2].Text)
	}
}
