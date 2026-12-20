package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"

	"github.com/getlatentic/gusto/internal/record"
	"github.com/getlatentic/gusto/pkg/task"
)

// Ask runs the command that says pass or fail and writes nothing, until it ends or ctx does. An agent reporting success is a
// claim; this is the check, and a re-run of it has to leave the record it is checking untouched.
func Ask(ctx context.Context, spec task.Spec, dir task.Dir) (record.Verdict, []byte, error) {
	command, err := checkCommand(ctx, spec, dir, nil, agent{})
	if err != nil {
		return record.Verdict{}, nil, err
	}
	return askWith(spec, command)
}

// checkCommand is the task's check, to run in its working folder as the agent with env, or this process's environment when env is nil.
func checkCommand(ctx context.Context, spec task.Spec, dir task.Dir, env []string, as agent) (*exec.Cmd, error) {
	if len(spec.Check) == 0 {
		return nil, errors.New("the task names no check")
	}
	command := exec.CommandContext(ctx, spec.Check[0], spec.Check[1:]...)
	command.Dir = dir.WorkingFolder()
	command.Env = env
	// The check runs the repository's own code, as untrusted as the harness.
	as.runAs(command)
	return command, nil
}

// askWith runs a check command already prepared, in a box or here.
func askWith(spec task.Spec, command *exec.Cmd) (record.Verdict, []byte, error) {
	output := &headWriter{most: mostCheckOutput}
	command.Stdout, command.Stderr, command.WaitDelay = output, output, pipeGrace
	_ = command.Run()
	endGroup(command)
	// A process the check left running does not make it fail, nor keep it from ending: its code is its answer.
	code := command.ProcessState.ExitCode()
	return record.Verdict{Command: spec.Check, Code: code, Passed: code == 0}, output.kept(), nil
}

// mostCheckOutput is how much of a check's output is kept: the check runs the repository's own code, which may print without end.
const mostCheckOutput = 16 << 20

// headWriter keeps the first most bytes written to it, takes the rest without keeping it, and says so at the end.
type headWriter struct {
	buf  bytes.Buffer
	most int
	cut  bool
}

func (w *headWriter) Write(p []byte) (int, error) {
	room := max(w.most-w.buf.Len(), 0)
	w.cut = w.cut || len(p) > room
	w.buf.Write(p[:min(len(p), room)])
	return len(p), nil
}

func (w *headWriter) kept() []byte {
	if w.cut {
		fmt.Fprintf(&w.buf, "\n[the rest of the output, after %d MiB, was not kept]\n", w.most>>20)
	}
	return w.buf.Bytes()
}

// checkWith runs the check within the run's ctx, in a process group that ends with it, behind a wall when wrap is given, and
// keeps the answer and the whole output in the record.
func checkWith(ctx context.Context, spec task.Spec, dir task.Dir, env []string, wrap func(*exec.Cmd), as agent) (record.Verdict, error) {
	command, err := checkCommand(ctx, spec, dir, env, as)
	if err != nil {
		return record.Verdict{}, err
	}
	ownGroup(command)
	if wrap != nil {
		wrap(command)
	}
	verdict, output, err := askWith(spec, command)
	if err != nil {
		return record.Verdict{}, err
	}
	return verdict, keepCheck(dir, verdict, output)
}

// keepCheck writes the check's answer and its whole output into the record.
func keepCheck(dir task.Dir, verdict record.Verdict, output []byte) error {
	if err := dir.WriteOut("gate.log", output); err != nil {
		return err
	}
	text, err := json.MarshalIndent(verdict, "", "  ")
	if err != nil {
		return err
	}
	return dir.WriteOut("gates.json", append(text, '\n'))
}
