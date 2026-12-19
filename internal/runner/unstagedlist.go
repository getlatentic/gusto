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

// Unstaged is what UnstagedList holds: some of the paths left out, and how many were. All says nothing of the folder was recorded,
// because of the paths named.
type Unstaged struct {
	Paths []string
	Count int
	All   bool
}

// writeUnstaged writes UnstagedList when the scan left anything out, and removes one the agent left there otherwise: only the runner
// writes it.
func writeUnstaged(dir task.Dir, scan folderScan) error {
	if err := dir.RemoveOut(UnstagedList); err != nil {
		return err
	}
	left := withoutRepeats(append(append([]string{}, scan.unreadable...), scan.unstageable...))
	if len(left) == 0 {
		return nil
	}
	return writeUnstagedList(dir, Unstaged{Paths: left[:min(len(left), mostUnstagedNamed)], Count: len(left)})
}

func writeUnstagedList(dir task.Dir, left Unstaged) error {
	data, err := json.Marshal(left)
	if err != nil {
		return err
	}
	return dir.WriteOut(UnstagedList, data)
}

// writeUnrecorded keeps the record of a turn whose folder could not be staged at its start or its end, because of the file named:
// an empty diff.patch, no turn.patch, and UnstagedList saying nothing of the folder was recorded.
func writeUnrecorded(dir task.Dir, because string) error {
	if err := dir.RemoveOut(OwnPatch); err != nil {
		return err
	}
	if err := dir.WriteOut("diff.patch", nil); err != nil {
		return err
	}
	return writeUnstagedList(dir, Unstaged{Paths: []string{because}, Count: 1, All: true})
}
