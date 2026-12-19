package runner

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// mostNormalizedFiles and mostNormalizedBytes bound the files whose line endings are compared: the ones a pull brought with CRLF
// that the folder's text=auto attribute makes the runner stage as LF.
const (
	mostNormalizedFiles = 256
	mostNormalizedBytes = 1 << 20
)

// withNormalizedAsTheyEnd takes, as it ends, each file that is the brought one with its CRLF line endings turned to LF, where the
// folder's attributes say text=auto. Git leaves such a file alone when its own index holds it with CRLF, so the pull's file is clean
// to git; the runner's index does not hold it yet, so it stages the file as LF and the base's CRLF copy would show as the turn's.
func withNormalizedAsTheyEnd(ctx context.Context, g turnGit, base, after string) (string, error) {
	differ, err := filesDiffering(ctx, g, base, after)
	if err != nil || len(differ) == 0 {
		return base, err
	}
	auto, err := textAutoOf(ctx, g, after, differ)
	if err != nil || len(auto) == 0 {
		return base, err
	}
	var info bytes.Buffer
	for _, entry := range auto {
		same, err := sameButForCRLF(ctx, g, entry)
		if err != nil {
			return "", err
		}
		if same {
			fmt.Fprintf(&info, "%s %s\t%s\x00", entry.newMode, entry.newObject, entry.path)
		}
	}
	if info.Len() == 0 {
		return base, nil
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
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

// sameButForCRLF says the end's blob is the base's with each CRLF turned to LF, both small enough to read.
func sameButForCRLF(ctx context.Context, g turnGit, entry rawEntry) (bool, error) {
	was, ok, err := smallBlob(ctx, g, entry.object)
	if err != nil || !ok || !bytes.Contains(was, []byte("\r\n")) {
		return false, err
	}
	now, ok, err := smallBlob(ctx, g, entry.newObject)
	if err != nil || !ok {
		return false, err
	}
	return bytes.Equal(bytes.ReplaceAll(was, []byte("\r\n"), []byte("\n")), now), nil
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
