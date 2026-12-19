package runner

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/getlatentic/gusto/pkg/task"
)

// diffWithoutFolder writes the record of a turn that took its working folder away, and says whether it did. A folder removed is
// every file deleted. One that is no longer a folder the runner may read, as one made unreadable is, cannot be staged, so the turn
// keeps a record that says so. The working folder may be a link to the folder, as the rest of the runner takes it.
func diffWithoutFolder(ctx context.Context, dir task.Dir, before Start) (bool, error) {
	switch folderStateOf(dir.WorkingFolder()) {
	case folderRemoved:
		slog.Warn("the turn removed its working folder", "task", dir.Path())
		return true, writeRemoved(ctx, dir, before)
	case folderUnreadable:
		slog.Warn("the working folder cannot be read, so the turn's changes are not recorded", "task", dir.Path())
		return true, writeUnrecorded(dir, ".")
	}
	return false, nil
}

type folderState int

const (
	folderReadable folderState = iota
	folderRemoved
	folderUnreadable
)

// folderStateOf says whether the working folder is a folder the runner can list, is gone, or is neither.
func folderStateOf(folder string) folderState {
	info, err := os.Stat(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return folderRemoved
	case err != nil || !info.IsDir():
		return folderUnreadable
	}
	opened, err := os.Open(folder)
	if err != nil {
		return folderUnreadable
	}
	defer opened.Close()
	if _, err := opened.ReadDir(1); err != nil && !errors.Is(err, io.EOF) {
		return folderUnreadable
	}
	return folderReadable
}

// writeRemoved writes diff.patch as the start's files all deleted, and no turn.patch: with no folder there is no repository to
// tell a pull apart in.
func writeRemoved(ctx context.Context, dir task.Dir, before Start) error {
	if err := dir.RemoveOut(OwnPatch); err != nil {
		return err
	}
	if err := writeUnstaged(dir, folderScan{}); err != nil {
		return err
	}
	empty, err := gitOut(ctx, ownObjects(dir), strings.NewReader(""), "mktree")
	if err != nil {
		return err
	}
	return writeWholePatch(ctx, dir, ownObjects(dir), before, strings.TrimSpace(string(empty)))
}
