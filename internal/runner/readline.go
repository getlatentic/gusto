package runner

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// mostLine is how long a line of the agent's output is kept: 4 MiB.
const mostLine = 4 * 1024 * 1024

// readLine is the next line of a pipe without its line end. The first most bytes of a longer line are kept and the rest is read and
// dropped, so one long line neither stops the reading, which would leave the process blocked on a pipe nobody empties, nor is held
// whole. It fails when the pipe ends with nothing left to give.
func readLine(reader *bufio.Reader, most int) (string, error) {
	var line []byte
	for {
		part, err := reader.ReadSlice('\n')
		line = append(line, part[:min(len(part), max(most-len(line), 0))]...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil && (len(line) == 0 || !errors.Is(err, io.EOF)) {
			return "", err
		}
		return strings.TrimSuffix(strings.TrimSuffix(string(line), "\n"), "\r"), nil
	}
}
