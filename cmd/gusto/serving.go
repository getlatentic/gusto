package main

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/getlatentic/gusto/internal/filelock"
)

// servingLock is the file every server on a data directory holds shared while it runs, and a rollback holds alone, so the data is
// never taken back under a server and no server starts on data a rollback is changing. Servers that share a directory, as cells
// on one network disk do, all hold it at once.
func servingLock(stores storeSettings) string {
	return filepath.Join(indexesOf(stores).dataDir(), "serving.lock")
}

// holdServing holds the data directory for a server as long as it runs.
func holdServing(stores storeSettings) (*filelock.Held, error) {
	held, err := filelock.TryShared(servingLock(stores))
	if errors.Is(err, filelock.ErrHeld) {
		return nil, fmt.Errorf("gusto data rollback is changing the data in %s; start the server once it is done", indexesOf(stores).dataDir())
	}
	return held, err
}

// holdForRollback holds the data directory alone, while no server uses it.
func holdForRollback(stores storeSettings) (*filelock.Held, error) {
	held, err := filelock.Try(servingLock(stores))
	if errors.Is(err, filelock.ErrHeld) {
		return nil, fmt.Errorf("a gusto server is using the data in %s; stop it, and every server that shares the directory, then try again", indexesOf(stores).dataDir())
	}
	return held, err
}
