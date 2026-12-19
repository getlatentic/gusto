package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// mostNormalizedFiles and mostNormalizedBytes bound the files whose line endings are compared: the ones a pull brought with CRLF
// that the runner stages as LF.
const (
	mostNormalizedFiles = 256
	mostNormalizedBytes = 1 << 20
)

// errTooManyLineEndings says more files than mostNormalizedFiles have CRLF lines to be compared, so which are the pull's cannot be
// told, and the turn is given no turn.patch, as for any change the runner cannot tell apart.
var errTooManyLineEndings = errors.New("more files with CRLF line endings than the runner compares")

// withNormalizedAsTheyEnd takes a pulled CRLF file as the runner stages it. Git converts a file's CRLF to LF when it adds it, under
// a text=auto attribute or core.autocrlf, unless its own index already holds the file with CRLF; the runner's index does not yet,
// so it stages the file as LF where git calls it clean. What the working copy says decides whose the staged file is, by what
// became of it, without asking which setting converts:
//   - The working copy is the brought file exactly: git calls it clean, so the base takes the end's blob.
//   - The working copy has CRLF lines, is not the brought file, and the end holds it with its CRLF turned to LF: the turn edited
//     it and the runner converted it, so the base takes the brought file with its CRLF turned to LF, and the turn's hunks are
//     the lines it changed. Where that leaves no lines changed, the turn changed only line endings, and the base is left as it is.
//   - The working copy has no CRLF, or the end holds it as it is: the base is left as it was brought.
func withNormalizedAsTheyEnd(ctx context.Context, g turnGit, base, after string) (string, error) {
	differ, err := filesDiffering(ctx, g, base, after)
	if err != nil || len(differ) == 0 {
		return base, err
	}
	root, err := os.OpenRoot(workingFolderOf(g.dir))
	if err != nil {
		return base, nil
	}
	defer root.Close()
	info, err := normalizedEntries(ctx, g, root, differ)
	if err != nil || info.Len() == 0 {
		return base, err
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
}

// normalizedEntries is the index lines for each file of differ whose base is to change, the files with CRLF lines in the working
// folder first read, at most mostNormalizedFiles of them, in path order.
func normalizedEntries(ctx context.Context, g turnGit, root *os.Root, differ map[string]rawEntry) (bytes.Buffer, error) {
	paths := make([]string, 0, len(differ))
	for path := range differ {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	left := mostNormalizedFiles
	var info bytes.Buffer
	for _, path := range paths {
		entry := differ[path]
		working, ok := workingBytes(root, path)
		if !ok || !bytes.Contains(working, []byte("\r\n")) {
			continue
		}
		if left--; left < 0 {
			return info, errTooManyLineEndings
		}
		object, err := baseObjectFor(ctx, g, entry, working)
		if err != nil {
			return info, err
		}
		if object != "" {
			fmt.Fprintf(&info, "%s %s\t%s\x00", entry.mode, object, entry.path)
		}
	}
	return info, nil
}

// baseObjectFor is the blob the base is to hold for the file, whose working copy has CRLF lines, or nothing to leave it as it is.
func baseObjectFor(ctx context.Context, g turnGit, entry rawEntry, working []byte) (string, error) {
	brought, ok, err := smallBlob(ctx, g, entry.object)
	if err != nil || !ok || !convertible(brought) {
		return "", err
	}
	if bytes.Equal(working, brought) {
		return entry.newObject, nil
	}
	end, ok, err := smallBlob(ctx, g, entry.newObject)
	if err != nil || !ok || !bytes.Equal(end, toLF(working)) {
		return "", err
	}
	if bytes.Equal(toLF(brought), end) {
		return "", nil
	}
	return hashBlob(ctx, g, toLF(brought))
}

func toLF(contents []byte) []byte { return bytes.ReplaceAll(contents, []byte("\r\n"), []byte("\n")) }

// convertible says git would turn the contents' CRLF into LF as text: some CRLF, no NUL, and no CR that is not part of one.
func convertible(contents []byte) bool {
	if !bytes.Contains(contents, []byte("\r\n")) || bytes.IndexByte(contents, 0) >= 0 {
		return false
	}
	return bytes.Count(contents, []byte("\r")) == bytes.Count(contents, []byte("\r\n"))
}

// hashBlob writes the contents as a blob in the runner's repository and names it.
func hashBlob(ctx context.Context, g turnGit, contents []byte) (string, error) {
	out, err := gitOut(ctx, g.env, bytes.NewReader(contents), "hash-object", "-w", "--stdin")
	return strings.TrimSpace(string(out)), err
}

// workingBytes is the regular file's contents in the working folder, unless it is larger than mostNormalizedBytes.
func workingBytes(root *os.Root, path string) ([]byte, bool) {
	if info, err := root.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() > mostNormalizedBytes {
		return nil, false
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, mostNormalizedBytes+1))
	return contents, err == nil && len(contents) <= mostNormalizedBytes
}

// smallBlob is the blob's bytes, unless it is larger than mostNormalizedBytes.
func smallBlob(ctx context.Context, g turnGit, object string) ([]byte, bool, error) {
	size, err := gitOut(ctx, g.env, strings.NewReader(object+"\n"), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, false, err
	}
	var n int64
	if _, err := fmt.Sscan(string(size), &n); err != nil || n > mostNormalizedBytes {
		return nil, false, nil
	}
	data, err := gitOut(ctx, g.env, nil, "cat-file", "blob", object)
	return data, err == nil, err
}
