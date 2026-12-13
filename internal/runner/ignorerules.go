package runner

import (
	"context"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostIgnoreFiles is how many of the folder's .gitignore files the runner checks are themselves ignored.
const mostIgnoreFiles = 1 << 16

// revealHiddenRules stages each of the folder's ignore files that a rule in an ignore file the snapshot leaves out ignores, itself
// included: such a file hides from the record both itself and what it ignores. Staged, its rules are in the record, so a reader
// sees what they keep out. An ignore file kept out by a rule the record holds, as a package's own under an ignored folder is, stays
// out.
func revealHiddenRules(ctx context.Context, dir task.Dir, env []string, ignoreFiles []string) error {
	if len(ignoreFiles) == 0 {
		return nil
	}
	input := "./" + strings.Join(ignoreFiles, "\x00./") + "\x00"
	output, err := gitOut(ctx, env, strings.NewReader(input), "-C", dir.WorkingFolder(), "check-ignore", "-v", "-z", "--stdin")
	if exitedWith(err, 1) {
		return nil
	}
	if err != nil {
		return err
	}
	hiddenBy := map[string]string{}
	fields := splitNul(output)
	for i := 0; i+3 < len(fields); i += 4 {
		// A rule starting "!" un-ignores the path, and is listed all the same.
		if source, pattern, file := fields[i], fields[i+2], fields[i+3]; !strings.HasPrefix(pattern, "!") {
			hiddenBy[strings.TrimPrefix(file, "./")] = source
		}
	}
	var reveal []string
	for file, source := range hiddenBy {
		if _, sourceHidden := hiddenBy[source]; sourceHidden {
			reveal = append(reveal, file)
		}
	}
	if len(reveal) == 0 {
		return nil
	}
	return addForced(ctx, dir, env, reveal)
}
