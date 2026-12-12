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

// tableRefs is what a reftable holds: each ref, and the commit HEAD names.
type tableRefs struct {
	refs []namedRef
	head string
}

// objects is the commit each ref named under prefix names, or nothing when there are more than mostRefs.
func (t tableRefs) objects(prefix string) []string {
	var objects []string
	for _, ref := range t.refs {
		if strings.HasPrefix(ref.name, prefix) {
			objects = append(objects, ref.object)
		}
	}
	if len(objects) > mostRefs {
		return nil
	}
	return objects
}

// reftable is the repository's refs when it keeps them in a reftable, read as above.
func (a agentRepo) reftable() (tableRefs, bool) {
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
	ctx, cancel := context.WithTimeout(context.Background(), reftableDeadline)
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

// listTable lists the refs of the reftable copied into scratch, in a repository of the runner's around it.
func listTable(ctx context.Context, scratch, format string) (tableRefs, bool) {
	config := "[core]\n\trepositoryformatversion = 1\n[extensions]\n\trefStorage = reftable\n\tobjectFormat = " + format + "\n"
	for name, text := range map[string]string{"HEAD": "ref: refs/heads/.invalid\n", "config": config} {
		if os.WriteFile(filepath.Join(scratch, name), []byte(text), 0o600) != nil {
			return tableRefs{}, false
		}
	}
	for _, folder := range []string{"objects", "refs"} {
		if os.MkdirAll(filepath.Join(scratch, folder), 0o700) != nil {
			return tableRefs{}, false
		}
	}
	env := withVars(os.Environ(), "GIT_DIR="+scratch, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0")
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
	return table, true
}
