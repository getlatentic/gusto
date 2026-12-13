package runner

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostPatchedFile is the largest file diff.patch holds whole. Git reads both sides of a changed file whole to write it as a binary
// patch, and a file can claim far more than it holds, as a sparse one does.
const mostPatchedFile = 256 << 20

// writeWholePatch writes diff.patch, the difference from from to to. A file larger than mostPatchedFile, on either side, is written
// as git writes a file it does not read, "Binary files … differ", and logged: the patch names it, and will not apply it.
func writeWholePatch(ctx context.Context, dir task.Dir, env []string, before Start, to string) error {
	from := before.Tree
	files, err := indexEntries(dir)
	if err != nil {
		return err
	}
	g := turnGit{dir: dir, env: env, mostEntries: mostEntriesFor(before.Files + files)}
	huge, err := g.oversized(ctx, from, to, mostPatchedFile)
	if err != nil || len(huge) == 0 {
		if err == nil {
			err = writePatch(ctx, dir, "diff.patch", env, -1, from, to)
		}
		return err
	}
	slog.Warn("files larger than the runner patches whole are named in diff.patch without their contents", "task", dir.Path(),
		"files", len(huge), "first", huge[0].path)
	// The large files are taken out of both sides, which never meets a folder of the same name as putting one side back would.
	var trees [2]string
	for at, tree := range []string{from, to} {
		if trees[at], err = treeWith(ctx, g, tree, pathsOf(huge), "update-index", "-z", "--force-remove", "--stdin"); err != nil {
			return err
		}
	}
	var named bytes.Buffer
	for _, entry := range huge {
		writeNamedOnly(&named, entry)
	}
	return writeDiffs(ctx, dir, "diff.patch", env, -1, &named, []string{"diff", "--binary", trees[0], trees[1]})
}

// pathsOf is update-index --stdin -z input naming each entry's path.
func pathsOf(entries []rawEntry) *bytes.Buffer {
	var paths bytes.Buffer
	for _, entry := range entries {
		paths.WriteString(entry.path + "\x00")
	}
	return &paths
}

// writeNamedOnly writes a file's section of a patch as git writes one whose contents it does not show: its header, modes and
// objects, and "Binary files … differ". Git reads a file whole even to say that much, so the runner writes it. A file that became
// a link, or a link a file, is two sections, as git writes it.
func writeNamedOnly(to *bytes.Buffer, entry rawEntry) {
	const none = "000000"
	if entry.mode != none && entry.newMode != none && (entry.mode == "120000") != (entry.newMode == "120000") {
		writeNamedOnly(to, rawEntry{mode: entry.mode, object: entry.object, newMode: none, newObject: zeros(entry.object), path: entry.path})
		writeNamedOnly(to, rawEntry{mode: none, object: zeros(entry.newObject), newMode: entry.newMode, newObject: entry.newObject, path: entry.path})
		return
	}
	old, new := quotedPath("a/"+entry.path), quotedPath("b/"+entry.path)
	fmt.Fprintf(to, "diff --git %s %s\n", old, new)
	switch {
	case entry.mode == none:
		fmt.Fprintf(to, "new file mode %s\nindex %s..%s\n", entry.newMode, entry.object, entry.newObject)
		old = "/dev/null"
	case entry.newMode == none:
		fmt.Fprintf(to, "deleted file mode %s\nindex %s..%s\n", entry.mode, entry.object, entry.newObject)
		new = "/dev/null"
	case entry.mode != entry.newMode && entry.object == entry.newObject:
		fmt.Fprintf(to, "old mode %s\nnew mode %s\n", entry.mode, entry.newMode)
		return
	case entry.mode != entry.newMode:
		fmt.Fprintf(to, "old mode %s\nnew mode %s\nindex %s..%s\n", entry.mode, entry.newMode, entry.object, entry.newObject)
	default:
		fmt.Fprintf(to, "index %s..%s %s\n", entry.object, entry.newObject, entry.mode)
	}
	fmt.Fprintf(to, "Binary files %s and %s differ\n", old, new)
}

func zeros(object string) string { return strings.Repeat("0", len(object)) }

// quotedPath is a path as git writes it in a patch: as it is, or, holding a byte git will not show plainly, in double quotes with
// that byte escaped as C escapes it, or as three octal digits.
func quotedPath(name string) string {
	plain := true
	for i := 0; i < len(name); i++ {
		if c := name[i]; c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			plain = false
		}
	}
	if plain {
		return name
	}
	var quoted strings.Builder
	quoted.WriteByte('"')
	for i := 0; i < len(name); i++ {
		quoted.WriteString(escapedByte(name[i]))
	}
	quoted.WriteByte('"')
	return quoted.String()
}

func escapedByte(c byte) string {
	if escape, named := cEscapes[c]; named {
		return escape
	}
	if c < 0x20 || c >= 0x7f {
		return fmt.Sprintf("\\%03o", c)
	}
	return string(c)
}

var cEscapes = map[byte]string{'\a': `\a`, '\b': `\b`, '\t': `\t`, '\n': `\n`, '\v': `\v`, '\f': `\f`, '\r': `\r`, '"': `\"`, '\\': `\\`}

// oversized is each file that differs between from and to and is larger than most on either side.
func (g turnGit) oversized(ctx context.Context, from, to string, most int64) ([]rawEntry, error) {
	entries, err := g.changes(ctx, from, to)
	if err != nil {
		return nil, err
	}
	objects := blobsOf(entries)
	if objects == "" {
		return nil, nil
	}
	sizes, err := gitOut(ctx, g.env, strings.NewReader(objects), "cat-file", "--batch-check=%(objectname) %(objectsize)")
	if err != nil {
		return nil, err
	}
	large := map[string]bool{}
	for _, line := range strings.Split(string(sizes), "\n") {
		object, size, _ := strings.Cut(line, " ")
		if n, err := strconv.ParseInt(size, 10, 64); err == nil && n > most {
			large[object] = true
		}
	}
	var huge []rawEntry
	for _, entry := range entries {
		if large[entry.object] || large[entry.newObject] {
			huge = append(huge, entry)
		}
	}
	return huge, nil
}
