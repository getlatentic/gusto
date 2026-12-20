package runner

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
)

// mostPointer is the largest blob read as a git-lfs pointer; the spec keeps pointers under 1024 bytes.
const mostPointer = 1024

// mostPointedFiles is how many files git-lfs keeps the runner hashes in a turn, and mostPointedBytes how much of them in all.
const (
	mostPointedFiles = 1000
	mostPointedBytes = 8 << 30
)

// lfsPointer is a file whose base side is a git-lfs pointer, with the contents' SHA-256 and size it names.
type lfsPointer struct {
	file rawEntry
	sum  string
	size int64
}

// lfsPointers is each of the files whose base side is a git-lfs pointer.
func lfsPointers(ctx context.Context, g turnGit, files map[string]rawEntry) ([]lfsPointer, error) {
	var asked strings.Builder
	var order []rawEntry
	for _, file := range files {
		asked.WriteString(file.object + "\n")
		order = append(order, file)
	}
	output, err := gitOut(ctx, g.env, strings.NewReader(asked.String()), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, err
	}
	var small strings.Builder
	var smallFiles []rawEntry
	for at, line := range strings.Split(strings.TrimSuffix(string(output), "\n"), "\n") {
		if size, err := strconv.Atoi(line); err == nil && size <= mostPointer && at < len(order) {
			small.WriteString(order[at].object + "\n")
			smallFiles = append(smallFiles, order[at])
		}
	}
	if len(smallFiles) == 0 {
		return nil, nil
	}
	contents, err := gitOut(ctx, g.env, strings.NewReader(small.String()), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	return pointersIn(contents, smallFiles)
}

// pointersIn reads `cat-file --batch` output for the files, in order, and is those whose blob is a git-lfs pointer.
func pointersIn(contents []byte, files []rawEntry) ([]lfsPointer, error) {
	reader := bufio.NewReader(bytes.NewReader(contents))
	var pointers []lfsPointer
	for _, file := range files {
		header, err := reader.ReadString('\n')
		fields := strings.Fields(header)
		if err != nil || len(fields) != 3 {
			return nil, errors.New("cat-file --batch wrote an unexpected header")
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size > mostPointer {
			return nil, errors.New("cat-file --batch wrote an unexpected size")
		}
		blob := make([]byte, size+1)
		if _, err := io.ReadFull(reader, blob); err != nil {
			return nil, err
		}
		if sum, pointed, ok := parsePointer(blob[:size]); ok {
			pointers = append(pointers, lfsPointer{file: file, sum: sum, size: pointed})
		}
	}
	return pointers, nil
}

// parsePointer reads a git-lfs pointer: its first line names the spec, and it names a sha256 object and a size.
func parsePointer(blob []byte) (sum string, size int64, ok bool) {
	lines := strings.Split(strings.TrimSuffix(string(blob), "\n"), "\n")
	if len(lines) < 3 || lines[0] != "version https://git-lfs.github.com/spec/v1" {
		return "", 0, false
	}
	size = -1
	for _, line := range lines[1:] {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "oid":
			sum, _ = strings.CutPrefix(value, "sha256:")
		case "size":
			size, _ = strconv.ParseInt(value, 10, 64)
		}
	}
	if decoded, err := hex.DecodeString(sum); err != nil || len(decoded) != sha256.Size || size < 0 {
		return "", 0, false
	}
	return strings.ToLower(sum), size, true
}

// holdingPointed is the files whose staged contents are exactly what their pointer names. Past mostPointedFiles files or
// mostPointedBytes bytes, the rest are not hashed, and stay the turn's.
func holdingPointed(ctx context.Context, g turnGit, pointers []lfsPointer) ([]rawEntry, error) {
	pointers = pointers[:min(len(pointers), mostPointedFiles)]
	sized, err := stagedSizes(ctx, g, pointers)
	if err != nil {
		return nil, err
	}
	var held []rawEntry
	var hashed int64
	for at, pointer := range pointers {
		if sized[at] != pointer.size {
			continue
		}
		if hashed+pointer.size > mostPointedBytes {
			break
		}
		hashed += pointer.size
		sum := sha256.New()
		counted := &countingWriter{to: sum}
		if err := gitTo(ctx, counted, g.env, nil, "cat-file", "blob", pointer.file.newObject); err != nil {
			return nil, err
		}
		if counted.n == pointer.size && hex.EncodeToString(sum.Sum(nil)) == pointer.sum {
			held = append(held, pointer.file)
		}
	}
	return held, nil
}

// stagedSizes is the size of each pointer's file as staged, in order; -1 for one git could not say.
func stagedSizes(ctx context.Context, g turnGit, pointers []lfsPointer) ([]int64, error) {
	var asked strings.Builder
	for _, pointer := range pointers {
		asked.WriteString(pointer.file.newObject + "\n")
	}
	output, err := gitOut(ctx, g.env, strings.NewReader(asked.String()), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, err
	}
	sizes := make([]int64, len(pointers))
	lines := strings.Split(string(output), "\n")
	for at := range sizes {
		sizes[at] = -1
		if at < len(lines) {
			if size, err := strconv.ParseInt(lines[at], 10, 64); err == nil {
				sizes[at] = size
			}
		}
	}
	return sizes, nil
}

// countingWriter writes to another writer and counts what it wrote.
type countingWriter struct {
	to io.Writer
	n  int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.to.Write(p)
	c.n += int64(n)
	return n, err
}
