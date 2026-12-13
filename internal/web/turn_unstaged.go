package web

import (
	"encoding/json"
	"io"
	"os"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// mostUnstagedRead is how much of a turn's list of what its snapshots left out is read: more than the runner writes.
const mostUnstagedRead = 8 << 20

// unstagedOf is what the turn's snapshots left out of its patches, as the runner listed it, with at most mostLeftOut paths named;
// none when the runner left nothing out or the list cannot be read. All says nothing of the folder was recorded.
func unstagedOf(dir task.Dir) runner.Unstaged {
	none := runner.Unstaged{Paths: []string{}}
	if !dir.PlainOut(runner.UnstagedList) {
		return none
	}
	file, err := os.Open(dir.OutFile(runner.UnstagedList))
	if err != nil {
		return none
	}
	defer file.Close()
	var left runner.Unstaged
	if err := json.NewDecoder(io.LimitReader(file, mostUnstagedRead)).Decode(&left); err != nil || left.Paths == nil {
		return none
	}
	return runner.Unstaged{Paths: left.Paths[:min(len(left.Paths), mostLeftOut)], Count: max(left.Count, len(left.Paths)), All: left.All}
}
