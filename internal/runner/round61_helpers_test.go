//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
)

func osChmod(p string) error { return os.Chmod(p, 0o755) }

func r55GitEnv(folder, env string, args ...string) bool {
	c := exec.Command("git", append([]string{"-C", folder, "-c", "user.name=x", "-c", "user.email=x@example.com", "-c", "core.editor=true"}, args...)...)
	c.Env = append(os.Environ(), "GIT_EDITOR=true", env)
	return c.Run() == nil
}
