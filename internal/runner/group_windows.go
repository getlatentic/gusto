package runner

import "os/exec"

// ownGroup does nothing on Windows, where a task's harness does not run: the run is in a Linux box.
func ownGroup(command *exec.Cmd) {}

// endGroup does nothing on Windows, for the same reason.
func endGroup(command *exec.Cmd) {}
