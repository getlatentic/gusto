package runner

import (
	"encoding/json"

	"github.com/getlatentic/gusto/pkg/task"
)

// UnstagedList is the file of the record naming what the snapshots left out of the turn's patches: paths git could not stage, or
// not in time, and folders git would wait on. Its changes may hold more than the patches show.
const UnstagedList = "unstaged.json"

// mostUnstagedNamed is how many paths UnstagedList names; it counts the rest.
const mostUnstagedNamed = 1000

// Unstaged is what UnstagedList holds: some of the paths left out, and how many were.
type Unstaged struct {
	Paths []string
	Count int
}

// writeUnstaged writes UnstagedList when the scan left anything out, and removes one the agent left there otherwise: only the runner
// writes it.
func writeUnstaged(dir task.Dir, scan folderScan) error {
	if err := dir.RemoveOut(UnstagedList); err != nil {
		return err
	}
	left := append(append([]string{}, scan.unreadable...), scan.unstageable...)
	if len(left) == 0 {
		return nil
	}
	data, err := json.Marshal(Unstaged{Paths: left[:min(len(left), mostUnstagedNamed)], Count: len(left)})
	if err != nil {
		return err
	}
	return dir.WriteOut(UnstagedList, data)
}
