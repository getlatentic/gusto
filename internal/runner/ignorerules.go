package runner

import (
	"context"
	"path"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// ignoreBatch is how many of the folder's ignore files one check-ignore is asked about, so what is sent to it and read back stays
// small however many the folder holds.
const ignoreBatch = 1 << 14

// revealHiddenRules stages each of the folder's ignore files that a rule in an ignore file the snapshot leaves out ignores, itself
// included: such a file hides from the record both itself and what it ignores. Staged, its rules are in the record, so a reader
// sees what they keep out. An ignore file kept out by a rule the record holds, as a package's own under an ignored folder is, stays
// out.
func revealHiddenRules(ctx context.Context, dir task.Dir, env []string, ignoreFiles []string) error {
	// hidden is, by the folder an ignore file is in, the file and the folder of the ignore file whose rule ignores it.
	hidden := map[string]hiddenRule{}
	for start := 0; start < len(ignoreFiles); start += ignoreBatch {
		batch := ignoreFiles[start:min(start+ignoreBatch, len(ignoreFiles))]
		if err := noteHidden(ctx, dir, env, batch, hidden); err != nil {
			return err
		}
	}
	var reveal []string
	for _, rule := range hidden {
		if _, sourceHidden := hidden[rule.byFolder]; sourceHidden {
			reveal = append(reveal, rule.file)
		}
	}
	if len(reveal) == 0 {
		return nil
	}
	return addForced(ctx, dir, env, reveal)
}

// hiddenRule is an ignore file that a rule ignores, and the folder of the ignore file that rule is in ("" for one outside the
// working tree's folders, such as .git/info/exclude).
type hiddenRule struct{ file, byFolder string }

// noteHidden adds to hidden each of files that a rule ignores. Git names a rule's source as the path it read, ".gitignore" in its
// own case, while a file system that ignores case may hold it as ".GITIGNORE": both are matched by their folder, which git names as
// the folder is.
func noteHidden(ctx context.Context, dir task.Dir, env []string, files []string, hidden map[string]hiddenRule) error {
	input := "./" + strings.Join(files, "\x00./") + "\x00"
	output, err := gitOut(ctx, env, strings.NewReader(input), "-C", dir.WorkingFolder(), "check-ignore", "-v", "-z", "--stdin")
	if exitedWith(err, 1) {
		return nil
	}
	if err != nil {
		return err
	}
	fields := splitNul(output)
	for i := 0; i+3 < len(fields); i += 4 {
		// A rule starting "!" un-ignores the path, and is listed all the same.
		if source, pattern, file := fields[i], fields[i+2], strings.TrimPrefix(fields[i+3], "./"); !strings.HasPrefix(pattern, "!") {
			hidden[path.Dir(file)] = hiddenRule{file: file, byFolder: folderOfRule(source)}
		}
	}
	return nil
}

// folderOfRule is the folder of the working tree whose .gitignore a rule's source is, or "" for any other source.
func folderOfRule(source string) string {
	source = strings.TrimPrefix(source, "./")
	if path.Base(source) != ".gitignore" {
		return ""
	}
	return path.Dir(source)
}
