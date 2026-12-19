package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"
)

// readDocument reads a JSON file as it is written, without a Go type in the
// way, so a value a policy replaced with a marker is read as the marker.
func readDocument(file string) (any, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	reader := json.NewDecoder(bytes.NewReader(text))
	reader.UseNumber()
	var value any
	err = reader.Decode(&value)
	return value, err
}

// readLines reads a JSON-lines file. A line that is not JSON is kept as the
// text it is, because leaving it out would hide that it was there.
func readLines(file string) ([]any, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	lines := []any{}
	scanner := bufio.NewScanner(bytes.NewReader(text))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		if line := scanner.Bytes(); len(bytes.TrimSpace(line)) > 0 {
			lines = append(lines, lineValue(line))
		}
	}
	return lines, scanner.Err()
}

func lineValue(line []byte) any {
	reader := json.NewDecoder(bytes.NewReader(line))
	reader.UseNumber()
	var value any
	if err := reader.Decode(&value); err != nil {
		return string(line)
	}
	return value
}

func missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// changedFiles reads the paths a git patch touches from its headers. The
// b-side is the name after the change, which is what a reviewer looks for.
func changedFiles(patch io.Reader) ([]string, error) {
	seen := map[string]bool{}
	lines := bufio.NewReader(patch)
	for {
		line, err := wholeLine(lines)
		if header, found := bytes.CutPrefix(line, []byte("diff --git ")); found {
			if name, found := bSide(header); found {
				seen[name] = true
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	files := make([]string, 0, len(seen))
	for name := range seen {
		files = append(files, name)
	}
	sort.Strings(files)
	return files, nil
}

// mostHeaderLine is the longest line a patch's file header may be; a longer line is only passed over.
const mostHeaderLine = 64 << 10

// wholeLine is the next line, without its ending, when it may be a header: a line longer than mostHeaderLine, which a file's
// contents can be, is read to its end and given back empty, so no part of it is taken for the start of a line.
func wholeLine(lines *bufio.Reader) ([]byte, error) {
	var line []byte
	over := false
	for {
		part, err := lines.ReadSlice('\n')
		if over = over || len(line)+len(part) > mostHeaderLine; over {
			line = nil
		} else {
			line = append(line, part...)
		}
		if err != bufio.ErrBufferFull {
			return bytes.TrimRight(line, "\r\n"), err
		}
	}
}

// member reads one field of a document that may not be an object at all.
func member(document any, name string) (any, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return nil, false
	}
	value, found := object[name]
	return value, found
}

// bSide is the name after the change in a patch's "diff --git" header. Git quotes a name that holds a character it escapes, as
// "b/caf\303\251.txt", and writes the others bare.
func bSide(header []byte) (string, bool) {
	if at := bytes.LastIndex(header, []byte(` "b/`)); at >= 0 {
		if name, err := strconv.Unquote(string(header[at+1:])); err == nil {
			return strings.TrimPrefix(name, "b/"), true
		}
	}
	if at := bytes.LastIndex(header, []byte(" b/")); at >= 0 {
		return string(header[at+3:]), true
	}
	return "", false
}
