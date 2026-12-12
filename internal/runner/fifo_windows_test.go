//go:build windows

package runner_test

import "errors"

func mkfifo(string) error { return errors.New("windows has no FIFOs") }
