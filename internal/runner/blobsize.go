package runner

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// mostFile is the largest file git may read whole while the runner tells a turn's changes apart, for a turn whose whole difference
// is whole bytes. Objects are compressed, so a repository a few megabytes on disk can hold a file that unpacks into gigabytes; a
// file larger than this leaves the turn with only its whole difference.
func mostFile(whole int64) int64 { return 2*whole + 64<<20 }

// filesFit refuses when a file that differs between from and to, on either side, is larger than most bytes, before git reads it
// whole to merge or compare it.
func filesFit(ctx context.Context, env []string, most int64, from, to string) error {
	raw, err := gitOut(ctx, env, nil, "diff-tree", "-r", "-z", "--no-renames", from, to)
	if err != nil {
		return err
	}
	objects := blobsOf(rawEntries(raw))
	if objects == "" {
		return nil
	}
	sizes, err := gitOut(ctx, env, strings.NewReader(objects), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return err
	}
	for _, line := range strings.Fields(string(sizes)) {
		if size, err := strconv.ParseInt(line, 10, 64); err == nil && size > most {
			return fmt.Errorf("a file of %d bytes is larger than the %d the runner reads whole", size, most)
		}
	}
	return nil
}

// blobsOf is each file object the entries name, on either side, a line each: not a gitlink's commit, nor the zeros of a side the
// file is not on.
func blobsOf(entries []rawEntry) string {
	var objects strings.Builder
	for _, entry := range entries {
		for _, side := range [][2]string{{entry.mode, entry.object}, {entry.newMode, entry.newObject}} {
			if side[0] != "160000" && strings.Trim(side[1], "0") != "" {
				objects.WriteString(side[1] + "\n")
			}
		}
	}
	return objects.String()
}
