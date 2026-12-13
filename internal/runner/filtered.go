package runner

import (
	"bytes"
	"context"
	"fmt"
	"strings"
)

// withFilteredAsTheyEnd takes, as it ends, each file git-lfs keeps that the turn left as it was brought. The runner stages files
// without the agent's filters, so a file a pull checked out through git-lfs is staged as its contents while the base holds the
// pointer the pull brought. The pointer names the contents' SHA-256 and size, so a file staged with exactly those contents is the
// pulled one, whatever the agent's repository says; a file the turn changed has other contents, and stays the turn's.
func withFilteredAsTheyEnd(ctx context.Context, g turnGit, base, after string) (string, error) {
	differ, err := filesDiffering(ctx, g, base, after)
	if err != nil || len(differ) == 0 {
		return base, err
	}
	filtered, err := filteredOf(ctx, g, after, differ)
	if err != nil || len(filtered) == 0 {
		return base, err
	}
	pointers, err := lfsPointers(ctx, g, filtered)
	if err != nil || len(pointers) == 0 {
		return base, err
	}
	unchanged, err := holdingPointed(ctx, g, pointers)
	if err != nil || len(unchanged) == 0 {
		return base, err
	}
	var info bytes.Buffer
	for _, entry := range unchanged {
		fmt.Fprintf(&info, "%s %s\t%s\x00", entry.newMode, entry.newObject, entry.path)
	}
	return treeWith(ctx, g, base, &info, "update-index", "-z", "--index-info")
}

// filesDiffering is each regular file the base and the end both hold, with other contents, by path.
func filesDiffering(ctx context.Context, g turnGit, base, after string) (map[string]rawEntry, error) {
	entries, err := g.changes(ctx, base, after)
	if err != nil {
		return nil, err
	}
	differ := map[string]rawEntry{}
	for _, entry := range entries {
		if regularMode(entry.mode) && regularMode(entry.newMode) && entry.object != entry.newObject {
			differ[entry.path] = entry
		}
	}
	return differ, nil
}

func regularMode(mode string) bool { return mode == "100644" || mode == "100755" }

// filteredOf is each of the files a filter cleans, by the attributes the end tree holds, not the files in the folder.
func filteredOf(ctx context.Context, g turnGit, after string, files map[string]rawEntry) (map[string]rawEntry, error) {
	var paths strings.Builder
	for path := range files {
		paths.WriteString(path + "\x00")
	}
	env := withVars(g.env, "GIT_ATTR_SOURCE="+after)
	out, err := gitOut(ctx, env, strings.NewReader(paths.String()), "check-attr", "-z", "--stdin", "filter")
	if err != nil {
		return nil, err
	}
	filtered := map[string]rawEntry{}
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		if value := fields[i+2]; value != "unspecified" && value != "unset" && value != "set" {
			filtered[fields[i]] = files[fields[i]]
		}
	}
	return filtered, nil
}
