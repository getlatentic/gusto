package runner

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// withFilteredAsTheyEnd takes, as it ends, each file a filter cleans that the agent's git holds unchanged at the base's version.
// The runner stages files without the agent's filters, so a file a pull checked out through one, as git-lfs checks files out, is
// staged as its smudged bytes while the base holds the clean ones the pull brought. The agent's index tells the two apart: it
// names the clean object, and its record of the file's size and times still matches the file. A file the turn changed does not
// match, and stays the turn's.
func withFilteredAsTheyEnd(ctx context.Context, g turnGit, base, after string) (string, error) {
	differ, err := filesDiffering(ctx, g, base, after)
	if err != nil || len(differ) == 0 {
		return base, err
	}
	filtered, err := filteredOf(ctx, g, after, differ)
	if err != nil || len(filtered) == 0 {
		return base, err
	}
	unchanged, err := unchangedInAgentIndex(ctx, g, filtered)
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

// unchangedInAgentIndex is each of the files whose entry in the agent's index names the object the base holds for it and still
// matches the file in the folder, as git checks a file unchanged.
func unchangedInAgentIndex(ctx context.Context, g turnGit, files map[string]rawEntry) ([]rawEntry, error) {
	root, err := os.OpenRoot(workingFolderOf(g.dir))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	type candidate struct {
		file  rawEntry
		entry indexEntry
		info  fs.FileInfo
	}
	var candidates []candidate
	written, err := eachAgentEntry(ctx, g.dir, g.hashLen, func(entry indexEntry) error {
		file, wanted := files[string(entry.name)]
		if !wanted || hex.EncodeToString(entry.object) != file.object {
			return nil
		}
		if info, err := root.Lstat(filepath.FromSlash(file.path)); err == nil {
			candidates = append(candidates, candidate{file, entry, info})
		}
		return nil
	})
	var unchanged []rawEntry
	for _, c := range candidates {
		if matchesFile(c.entry, c.info, written) {
			unchanged = append(unchanged, c.file)
		}
	}
	return unchanged, err
}

// matchesFile says whether a file is as the index entry recorded it when the index was written: the same kind and size, changed
// last at the same times. A file changed in the same moment the index was written could have changed after, as git also judges.
func matchesFile(entry indexEntry, info fs.FileInfo, written time.Time) bool {
	if !info.Mode().IsRegular() || entry.size != uint32(info.Size()) || (info.Mode()&0o111 != 0) != (entry.mode == 0o100755) {
		return false
	}
	changed := info.ModTime()
	if !changed.Before(written) || !sameTime(entry.changed, indexTime{uint32(changed.Unix()), uint32(changed.Nanosecond())}) {
		return false
	}
	status, known := statusChanged(info)
	return !known || sameTime(entry.statusChanged, status)
}

// sameTime says whether an index's time is the file's. Git built without nanosecond times records none, and compares seconds.
func sameTime(recorded, file indexTime) bool {
	return recorded.seconds == file.seconds && (recorded.nanoseconds == 0 || recorded.nanoseconds == file.nanoseconds)
}
