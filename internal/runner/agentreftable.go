package runner

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A repository can keep its refs in a reftable, a binary format, instead of files. The runner does not read the agent's repository
// with git, so it copies the tables, each a plain file of the agent's own, into a repository of the runner's that holds nothing
// else, and lists the refs with git there.

// reftableDeadline is how long listing a reftable's refs may take.
const reftableDeadline = time.Minute

// tableName is the name git gives a table, and the only kind of name tables.list may list.
var tableName = regexp.MustCompile(`^0x[0-9a-f]+-0x[0-9a-f]+-[0-9a-f]+\.ref$`)

// tableRefs is what a reftable holds: each ref, the commit HEAD names, and the ref HEAD points at, when it points at one.
type tableRefs struct {
	refs          []namedRef
	head, headRef string
}

// tableMemo keeps a repository's reftable once listed. A repository is read by one goroutine.
type tableMemo struct {
	listed bool
	table  tableRefs
	found  bool
	// packed is the refs of packed-refs once read, as an agent's log can ask for a ref by the thousand.
	packed     []namedRef
	packedBy   map[string]string
	packedRead bool
}

// tableHead is the commit HEAD names when the repository keeps its refs in a reftable. A linked worktree keeps its own HEAD in
// tables of its own, pointing at a branch in the tables its worktrees share.
func (a agentRepo) tableHead(ctx context.Context) (string, bool) {
	own, ok := a.reftable(ctx)
	if !ok && a.common != nil {
		shared, ok := a.shared().reftable(ctx)
		return shared.head, ok
	}
	if !ok || own.head != "" || a.common == nil {
		return own.head, ok
	}
	shared, _ := a.shared().reftable(ctx)
	for _, ref := range shared.refs {
		if ref.name == own.headRef {
			return ref.object, true
		}
	}
	return "", true
}

// reftable is the repository's refs when it keeps them in a reftable, read as above, and once.
func (a agentRepo) reftable(ctx context.Context) (tableRefs, bool) {
	if a.tables != nil && a.tables.listed {
		return a.tables.table, a.tables.found
	}
	table, found := a.listReftable(ctx)
	if a.tables != nil {
		a.tables.listed, a.tables.table, a.tables.found = true, table, found
	}
	return table, found
}

func (a agentRepo) listReftable(ctx context.Context) (tableRefs, bool) {
	if info, err := a.root.Lstat("reftable"); err != nil || !info.IsDir() {
		return tableRefs{}, false
	}
	scratch, err := os.MkdirTemp("", "gusto-reftable-")
	if err != nil {
		return tableRefs{}, false
	}
	defer os.RemoveAll(scratch)
	format, ok := a.copyTables(scratch)
	if !ok {
		return tableRefs{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, reftableDeadline)
	defer cancel()
	return listTable(ctx, scratch, format)
}

// copyTables copies the tables tables.list names into scratch, and says the hash the first names objects in: "sha1" or "sha256".
func (a agentRepo) copyTables(scratch string) (string, bool) {
	list, ok := a.readPlain("reftable/tables.list", mostRef*16)
	if !ok || os.MkdirAll(filepath.Join(scratch, "reftable"), 0o700) != nil {
		return "", false
	}
	left, format := int64(mostRefsFile), "sha1"
	for at, name := range strings.Fields(string(list)) {
		if !tableName.MatchString(name) {
			return "", false
		}
		copied, header, ok := a.copyPlain("reftable/"+name, filepath.Join(scratch, "reftable", name), left)
		if !ok {
			return "", false
		}
		if at == 0 && len(header) >= 28 && header[4] == 2 && bytes.Equal(header[24:28], []byte("s256")) {
			format = "sha256"
		}
		left -= copied
	}
	return format, os.WriteFile(filepath.Join(scratch, "reftable", "tables.list"), list, 0o600) == nil
}

// copyPlain copies a regular file of the repository no larger than most bytes, and gives back its first bytes.
func (a agentRepo) copyPlain(name, to string, most int64) (int64, []byte, bool) {
	file, err := a.root.OpenFile(filepath.FromSlash(name), os.O_RDONLY|openFlags, 0)
	if err != nil {
		return 0, nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || sharedFile(info) || info.Size() > most {
		return 0, nil, false
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, nil, false
	}
	defer out.Close()
	header := &bytes.Buffer{}
	copied, err := io.Copy(io.MultiWriter(out, &cappedWriter{to: header, left: 28, quiet: true}), io.LimitReader(file, most))
	return copied, header.Bytes(), err == nil
}

// writeTableRepo makes scratch, holding a copy of reftables, a repository of the runner's around them.
func writeTableRepo(scratch, format string) error {
	config := "[core]\n\trepositoryformatversion = 1\n[extensions]\n\trefStorage = reftable\n\tobjectFormat = " + format + "\n"
	for name, text := range map[string]string{"HEAD": "ref: refs/heads/.invalid\n", "config": config} {
		if err := os.WriteFile(filepath.Join(scratch, name), []byte(text), 0o600); err != nil {
			return err
		}
	}
	for _, folder := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(scratch, folder), 0o700); err != nil {
			return err
		}
	}
	return nil
}

func tableEnv(scratch string) []string {
	return withVars(os.Environ(), append(noConfig(), "GIT_DIR="+scratch, "GIT_TERMINAL_PROMPT=0")...)
}

// listTable lists the refs of the reftable copied into scratch, in a repository of the runner's around it.
func listTable(ctx context.Context, scratch, format string) (tableRefs, bool) {
	if writeTableRepo(scratch, format) != nil {
		return tableRefs{}, false
	}
	env := tableEnv(scratch)
	listed := &cappedWriter{to: &bytes.Buffer{}, left: mostRefsFile}
	if err := gitTo(ctx, listed, env, nil, "for-each-ref", "--format=%(objectname) %(refname)"); err != nil {
		return tableRefs{}, false
	}
	var table tableRefs
	for _, line := range strings.Split(listed.to.(*bytes.Buffer).String(), "\n") {
		if object, name, found := strings.Cut(line, " "); found && objectName(object) != "" {
			table.refs = append(table.refs, namedRef{name: name, object: object})
		}
	}
	if head, err := gitLine(ctx, env, "rev-parse", "--verify", "-q", "HEAD"); err == nil {
		table.head = objectName(head)
	}
	if ref, err := gitLine(ctx, env, "symbolic-ref", "-q", "HEAD"); err == nil {
		table.headRef = ref
	}
	return table, true
}

// reftableLog is HEAD's log, when the repository keeps it in a reftable, written as git writes logs/HEAD: the commit each entry
// moved onto, its time, and its message. Listing it reads the commits, so it borrows the object directory objects.
func (a agentRepo) reftableLog(ctx context.Context, objects string) ([]byte, bool) {
	if info, err := a.root.Lstat("reftable"); err != nil || !info.IsDir() {
		return nil, false
	}
	scratch, err := os.MkdirTemp("", "gusto-reftable-")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(scratch)
	format, ok := a.copyTables(scratch)
	if !ok || writeTableRepo(scratch, format) != nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, reftableDeadline)
	defer cancel()
	env := withVars(tableEnv(scratch), "GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects)
	logged := &cappedWriter{to: &bytes.Buffer{}, left: mostRefsFile}
	err = gitTo(ctx, logged, env, nil, "log", "-g", "--date=unix", "--format=0 %H gusto <> %gd +0000%x09%gs", "HEAD")
	if err != nil {
		return nil, false
	}
	return unixReflog.ReplaceAll(logged.to.(*bytes.Buffer).Bytes(), []byte("$1")), true
}

// unixReflog is how git log names a reflog entry by its time, HEAD@{1700000000}, of which logs/HEAD keeps only the time.
var unixReflog = regexp.MustCompile(`HEAD@\{(\d+)\}`)
