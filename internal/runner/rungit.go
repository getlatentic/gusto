package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// gitDeadline is how long one step of the runner's git work may take: a snapshot, the whole difference, or telling the turn's own
// changes apart. The working folder is the agent's, and nothing it holds may keep a turn from ending.
const gitDeadline = 10 * time.Minute

// mostGitError is how much of what git says on failure is kept.
const mostGitError = 4 << 10

// errTooLarge is a patch that grew past what it may be.
var errTooLarge = errors.New("the patch is larger than it may be")

// gitOut runs git with env and returns what it printed, and what it said on failure.
func gitOut(ctx context.Context, env []string, input io.Reader, args ...string) ([]byte, error) {
	var output bytes.Buffer
	err := gitTo(ctx, &output, env, input, args...)
	return output.Bytes(), err
}

// gitTo runs git with env, writing what it prints to out.
func gitTo(ctx context.Context, out io.Writer, env []string, input io.Reader, args ...string) error {
	command := exec.CommandContext(ctx, "git", args...)
	command.Env = env
	command.Stdin = input
	command.Stdout = out
	// A program git starts that keeps its output open must not hold the runner past the deadline.
	command.WaitDelay = 10 * time.Second
	stderr := &cappedWriter{to: &bytes.Buffer{}, left: mostGitError, quiet: true}
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("git %s: %w", subcommand(args), ctx.Err())
		}
		return fmt.Errorf("git %s: %w: %s", subcommand(args), err, strings.TrimSpace(stderr.to.(*bytes.Buffer).String()))
	}
	return nil
}

// subcommand is the git command the arguments run, past a leading -C and its folder.
func subcommand(args []string) string {
	if len(args) > 2 && args[0] == "-C" {
		return args[2]
	}
	return args[0]
}

// gitLine is the first line git printed, read from no more than the first mostRecord bytes it printed.
func gitLine(ctx context.Context, env []string, args ...string) (string, error) {
	var output bytes.Buffer
	err := gitTo(ctx, &cappedWriter{to: &output, left: mostRecord, quiet: true}, env, nil, args...)
	line, _, _ := strings.Cut(output.String(), "\n")
	return strings.TrimSpace(line), err
}

// writePatch writes the difference between two trees to a file of the record, binary files whole so the patch applies, as git
// writes it and not held in memory. A patch that would grow past most bytes is not kept; less than zero is no limit.
func writePatch(ctx context.Context, dir task.Dir, name string, env []string, most int64, from, to string) error {
	path := dir.OutFile(name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	var out io.Writer = file
	capped := &cappedWriter{to: file, left: most}
	if most >= 0 {
		out = capped
	}
	err = gitTo(ctx, out, env, nil, "diff", "--binary", from, to)
	if capped.over {
		err = errTooLarge
	}
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

// cappedWriter writes at most left bytes. Past that it fails, and says it went over, or, quiet, drops the rest.
type cappedWriter struct {
	to    io.Writer
	left  int64
	quiet bool
	over  bool
}

func (c *cappedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > c.left {
		if !c.quiet {
			c.over = true
			return 0, errTooLarge
		}
		kept := c.left
		c.left = 0
		if _, err := c.to.Write(p[:kept]); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	c.left -= int64(len(p))
	return c.to.Write(p)
}

// exitedWith says whether git ran and exited with the code, as check-ignore says it matched nothing, or merge-base that two histories
// share nothing, by exiting 1.
func exitedWith(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}
