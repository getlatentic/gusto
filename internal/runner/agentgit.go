package runner

import (
	"bufio"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The agent writes its working folder's .git, and on a shared host the runner reads a copy fetched back from the box. Running git
// with that directory as the repository would read the agent's configuration, which can name programs (a lazy fetch's transport,
// an ssh command) and files (a FIFO an include waits on forever). So the runner reads the few refs it needs here, as plain files,
// and reads objects only through a repository of its own that borrows the agent's object directory once it has checked that
// directory holds nothing that leads elsewhere.

// agentRepo is the .git directory of a working folder, when it is a plain directory inside it.
type agentRepo struct {
	gitDir string
}

// Most bytes read from a ref file, and from packed-refs or FETCH_HEAD.
const (
	mostRef      = 4 << 10
	mostRefsFile = 64 << 20
)

// openAgentRepo is the working folder's .git when it is a directory of its own: a gitdir file or a link could lead to somebody
// else's repository on the host.
func openAgentRepo(workingFolder string) (agentRepo, bool) {
	gitDir := filepath.Join(workingFolder, ".git")
	info, err := os.Lstat(gitDir)
	if err != nil || !info.IsDir() {
		return agentRepo{}, false
	}
	return agentRepo{gitDir: gitDir}, true
}

// readPlain reads a regular file of the repository, up to most bytes. A link, a FIFO or a device is not read.
func (a agentRepo) readPlain(name string, most int64) ([]byte, bool) {
	path := filepath.Join(a.gitDir, filepath.FromSlash(name))
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > most {
		return nil, false
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, false
	}
	text, err := io.ReadAll(io.LimitReader(file, most))
	return text, err == nil
}

// head is the commit HEAD names, directly or through the branch it points at, or nothing.
func (a agentRepo) head() string {
	text, ok := a.readPlain("HEAD", mostRef)
	if !ok {
		return ""
	}
	return a.resolve(strings.TrimSpace(string(text)))
}

// resolve turns what HEAD holds into a commit name: the name itself, or the branch's, read loose or from packed-refs.
func (a agentRepo) resolve(held string) string {
	ref, symbolic := strings.CutPrefix(held, "ref: ")
	if !symbolic {
		return objectName(held)
	}
	if !strings.HasPrefix(ref, "refs/") || strings.Contains(ref, "..") {
		return ""
	}
	if text, ok := a.readPlain(ref, mostRef); ok {
		return objectName(strings.TrimSpace(string(text)))
	}
	for _, packed := range a.packedRefs() {
		if packed.name == ref {
			return packed.object
		}
	}
	return ""
}

type namedRef struct{ name, object string }

// packedRefs is each ref packed-refs lists. A peeled line (^...) and the header are not refs.
func (a agentRepo) packedRefs() []namedRef {
	text, ok := a.readPlain("packed-refs", mostRefsFile)
	if !ok {
		return nil
	}
	var refs []namedRef
	lines := bufio.NewScanner(bytes.NewReader(text))
	for lines.Scan() {
		object, name, found := strings.Cut(lines.Text(), " ")
		if found && objectName(object) != "" {
			refs = append(refs, namedRef{name: name, object: object})
		}
	}
	return refs
}

// fetched is every commit a fetch left a name for: the remote-tracking branches, loose and packed, and FETCH_HEAD.
func (a agentRepo) fetched() []string {
	var objects []string
	remotes := filepath.Join(a.gitDir, "refs", "remotes")
	_ = filepath.WalkDir(remotes, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return nil
		}
		name, _ := filepath.Rel(a.gitDir, path)
		if text, ok := a.readPlain(filepath.ToSlash(name), mostRef); ok {
			if object := objectName(strings.TrimSpace(string(text))); object != "" {
				objects = append(objects, object)
			}
		}
		return nil
	})
	for _, packed := range a.packedRefs() {
		if strings.HasPrefix(packed.name, "refs/remotes/") {
			objects = append(objects, packed.object)
		}
	}
	if text, ok := a.readPlain("FETCH_HEAD", mostRefsFile); ok {
		for _, line := range strings.Split(string(text), "\n") {
			if object := objectName(strings.SplitN(line, "\t", 2)[0]); object != "" {
				objects = append(objects, object)
			}
		}
	}
	return objects
}

// objectName is a full object name in hex, or nothing for anything else.
func objectName(text string) string {
	if len(text) != 40 && len(text) != 64 {
		return ""
	}
	for _, r := range text {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return ""
		}
	}
	return text
}

// objects is the repository's object directory when everything in it is the repository's own: plain directories and plain files,
// none a link, none shared with another file by a hard link, and no alternates naming another object directory.
func (a agentRepo) objects() (string, bool) {
	root := filepath.Join(a.gitDir, "objects")
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return "", false
	}
	for _, borrowed := range []string{"alternates", "http-alternates"} {
		if _, err := os.Lstat(filepath.Join(root, "info", borrowed)); !os.IsNotExist(err) {
			return "", false
		}
	}
	own := true
	_ = filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || !ownEntry(entry) {
			own = false
			return filepath.SkipAll
		}
		return nil
	})
	return root, own
}

// ownEntry is a directory, or a regular file no other name shares.
func ownEntry(entry fs.DirEntry) bool {
	if entry.IsDir() {
		return true
	}
	if !entry.Type().IsRegular() {
		return false
	}
	info, err := entry.Info()
	return err == nil && !sharedFile(info)
}
