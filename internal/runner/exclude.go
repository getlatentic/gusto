package runner

import (
	"os"
	"path/filepath"

	"github.com/getlatentic/gusto/pkg/task"
)

// mostExcludeFile is the most bytes of the agent's .git/info/exclude that are read: a longer file is not used, so a record shows what
// it would otherwise hide rather than cost what a huge pattern list does.
const mostExcludeFile = 64 << 10

// shareExclude gives the runner's repository the patterns of the agent's .git/info/exclude, which git keeps for files its person
// ignores without a .gitignore, so the record leaves out what the agent's own git leaves out. The file is read as text through the
// agent's repository folder, and no configuration of the agent's is read. A file that is not there, or is too long, leaves none.
func shareExclude(dir task.Dir) {
	target := filepath.Join(objectsOf(dir), "info", "exclude")
	var text []byte
	if repo, ok := openAgentRepo(workingFolderOf(dir)); ok {
		text, _ = repo.readPlain("info/exclude", mostExcludeFile)
		repo.close()
	}
	if len(text) == 0 {
		_ = os.Remove(target)
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err == nil {
		_ = os.WriteFile(target, text, 0o600)
	}
}
