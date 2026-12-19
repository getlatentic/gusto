package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// mostNormalizedFiles and mostNormalizedBytes bound the files whose line endings are compared: the ones a pull brought with CRLF
// that the folder's text=auto attribute makes the runner stage as LF.
const (
	mostNormalizedFiles = 256
	mostNormalizedBytes = 1 << 20
)

// withNormalizedAsTheyEnd takes a pulled CRLF file as the runner stages it, in the folder's text=auto attribute: git converts a
// file to LF when it adds it, unless its own index already holds the file with CRLF, and the runner's index does not yet. What
// the working copy says decides whose the staged LF file is.
//   - The working copy is the brought file exactly: git calls it clean, so the base takes the end's blob.
//   - The working copy still has CRLF lines but is not the brought file: the turn edited it, so the base takes the brought
//     file with its CRLF turned to LF, and the turn's hunks are the lines it changed.
//   - The working copy has no CRLF: the turn changed the line endings, which the base leaves as they were brought.
func withNormalizedAsTheyEnd(ctx context.Context, g turnGit, base, after string) (string, error) {
	differ, err := filesDiffering(ctx, g, base, after)
	if err != nil || len(differ) == 0 {
		return base, err
	}
	auto, err := textAutoOf(ctx, g, after, differ)
	if err != nil || len(auto) == 0 {
		return base, err
	}
	root, err := os.OpenRoot(workingFolderOf(g.dir))
	if err != nil {
		return base, nil
	}
	defer root.Close()
	var info bytes.Buffer
	for _, entry := range auto {
		object, err := baseObjectFor(ctx, g, root, entry)
		if err != nil {
			return "", err
		}
		if object != "" {
			fmt.Fprintf(&info, "%s %s\t%s\x00", entry.newMode, object, entry.path)
		}
	}
	if info.Len() == 0 {
		return base, nil
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
}

// baseObjectFor is the blob the base is to hold for the file, or nothing to leave it as it is.
func baseObjectFor(ctx context.Context, g turnGit, root *os.Root, entry rawEntry) (string, error) {
	brought, ok, err := smallBlob(ctx, g, entry.object)
	if err != nil || !ok || !convertible(brought) {
		return "", err
	}
	working, ok := workingBytes(root, entry.path)
	if !ok {
		return "", nil
	}
	switch {
	case bytes.Equal(working, brought):
		return entry.newObject, nil
	case bytes.Contains(working, []byte("\r\n")):
		return hashBlob(ctx, g, bytes.ReplaceAll(brought, []byte("\r\n"), []byte("\n")))
	}
	return "", nil
}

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

// textAutoOf is each of files the end tree's attributes mark text=auto, at most mostNormalizedFiles of them.
func textAutoOf(ctx context.Context, g turnGit, after string, files map[string]rawEntry) ([]rawEntry, error) {
	var paths strings.Builder
	for path := range files {
		paths.WriteString(path + "\x00")
	}
	env := withVars(g.env, "GIT_ATTR_SOURCE="+after)
	out, err := gitOut(ctx, env, strings.NewReader(paths.String()), "check-attr", "-z", "--stdin", "text")
	if err != nil {
		return nil, err
	}
	var auto []rawEntry
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+2 < len(fields) && len(auto) < mostNormalizedFiles; i += 3 {
		if fields[i+2] == "auto" {
			auto = append(auto, files[fields[i]])
		}
	}
	return auto, nil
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
