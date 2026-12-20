package runner

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The agent writes its working folder's .git, and on a shared host the runner reads a copy fetched back from the box. Running git
// with that directory as the repository would read the agent's configuration, which can name programs (a lazy fetch's transport,
// an ssh command) and files (a FIFO an include waits on forever). So the runner reads the few refs it needs here, as plain files,
// and reads objects only through a repository of its own that borrows the agent's object directory once it has checked that
// directory holds nothing that leads elsewhere.

// agentRepo is the .git directory of a working folder, when it is a plain directory inside it. Every file of it is opened through
// root, so no link in it leads outside it.
type agentRepo struct {
	gitDir string
	root   repoFolder
	// common is where a linked worktree's repository keeps the refs its worktrees share, or nil when that is root itself.
	common *repoFolder
	// tables keeps the refs of a reftable once listed, for root and for common, as listing copies the tables.
	tables, commonTables *tableMemo
	// packedBudget, when set, is how many more bytes of packed-refs files may be read across the repositories that share it.
	packedBudget *int64
}

// Most bytes read from a ref file, and from packed-refs, FETCH_HEAD or shallow.
const (
	mostRef      = 4 << 10
	mostRefsFile = 64 << 20
)

// openAgentRepo is the working folder's .git when it is a directory of its own: a gitdir file or a link could lead to somebody
// else's repository on the host. It is to be closed.
func openAgentRepo(workingFolder string) (agentRepo, bool) {
	gitDir, err := filepath.Abs(filepath.Join(workingFolder, ".git"))
	if err != nil {
		return agentRepo{}, false
	}
	if info, err := os.Lstat(gitDir); err != nil || !info.IsDir() {
		return agentRepo{}, false
	}
	top, err := os.OpenRoot(workingFolder)
	if err != nil {
		return agentRepo{}, false
	}
	defer top.Close()
	root, err := openFolder(top, ".git")
	if err != nil {
		return agentRepo{}, false
	}
	return agentRepo{gitDir: gitDir, root: repoFolder{root: root}, tables: &tableMemo{}}, true
}

func (a agentRepo) close() {
	a.root.Close()
	if a.common != nil {
		a.common.Close()
	}
}

// shared is where the repository keeps the refs all its worktrees share.
func (a agentRepo) shared() agentRepo {
	if a.common == nil {
		return a
	}
	return agentRepo{gitDir: a.common.Name(), root: *a.common, tables: a.commonTables, packedBudget: a.packedBudget}
}

// readPlain reads a regular file of the repository whole, when it is at most most bytes. A FIFO or a device is opened without
// waiting and not read.
func (a agentRepo) readPlain(name string, most int64) ([]byte, bool) {
	return a.readRegular(name, most, true)
}

// readStart is up to most bytes from the start of a regular file of the repository, however large it is.
func (a agentRepo) readStart(name string, most int64) ([]byte, bool) {
	return a.readRegular(name, most, false)
}

// readRegular reads up to most bytes of a regular file, or nothing of a larger one when whole is asked for. It reads into a
// buffer of what it reads, so a file at the cap costs its size and not the doubling io.ReadAll grows by.
func (a agentRepo) readRegular(name string, most int64, whole bool) ([]byte, bool) {
	file, err := a.root.OpenFile(filepath.FromSlash(name), os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || whole && info.Size() > most {
		return nil, false
	}
	text := make([]byte, min(info.Size(), most))
	n, err := io.ReadFull(file, text)
	if err != nil && err != io.ErrUnexpectedEOF {
		return nil, false
	}
	return text[:n], true
}

// head is the commit HEAD names, directly or through the branch it points at, or nothing.
func (a agentRepo) head(ctx context.Context) string {
	if head, ok := a.tableHead(ctx); ok {
		return head
	}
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
	if text, ok := a.shared().readPlain(ref, mostRef); ok && a.common != nil {
		return objectName(strings.TrimSpace(string(text)))
	}
	return a.shared().packedObject(ref)
}

type namedRef struct{ name, object string }

// packedRefs is each ref packed-refs lists. A peeled line (^...) and the header are not refs.
func (a agentRepo) packedRefs() []namedRef {
	if a.tables == nil {
		return a.readPackedRefs()
	}
	if !a.tables.packedRead {
		a.tables.packed, a.tables.packedRead = a.readPackedRefs(), true
		a.tables.packedBy = make(map[string]string, len(a.tables.packed))
		for _, packed := range a.tables.packed {
			a.tables.packedBy[packed.name] = packed.object
		}
	}
	return a.tables.packed
}

// packedObject is the commit packed-refs gives a ref, or "" when it lists none. The file is read and indexed once.
func (a agentRepo) packedObject(ref string) string {
	if a.packedBudget != nil {
		return a.findPacked(ref)
	}
	if a.tables == nil {
		for _, packed := range a.readPackedRefs() {
			if packed.name == ref {
				return packed.object
			}
		}
		return ""
	}
	a.packedRefs()
	return a.tables.packedBy[ref]
}

func (a agentRepo) readPackedRefs() []namedRef {
	if a.packedBudget != nil && *a.packedBudget <= 0 {
		return nil
	}
	text, ok := a.readPlain("packed-refs", mostRefsFile)
	if !ok {
		return nil
	}
	if a.packedBudget != nil {
		*a.packedBudget -= int64(len(text))
	}
	var refs []namedRef
	eachLine(text, func(line []byte) {
		object, name, found := bytes.Cut(line, []byte(" "))
		if found && objectName(string(object)) != "" {
			refs = append(refs, namedRef{name: string(name), object: string(object)})
		}
	})
	return refs
}

// mostRefs is how many refs of a repository the runner notes; past it, tags are passed over first, as a big repository has many.
const mostRefs = 10_000

// tips is the commit each of the repository's refs names, loose and packed: at most mostRefs, branches and others before tags.
func (a agentRepo) tips(ctx context.Context) []string {
	if table, ok := a.reftable(ctx); ok {
		return firstRefs(table.refs, "refs/")
	}
	refs := a.looseRefs(ctx, "refs")
	refs = append(refs, a.packedRefs()...)
	return firstRefs(refs, "refs/")
}

// firstRefs is the commit each ref under prefix names, at most mostRefs of them, refs that are not tags first.
func firstRefs(refs []namedRef, prefix string) []string {
	var objects, tags []string
	for _, ref := range refs {
		switch {
		case !strings.HasPrefix(ref.name, prefix):
		case strings.HasPrefix(ref.name, "refs/tags/"):
			tags = append(tags, ref.object)
		default:
			objects = append(objects, ref.object)
		}
	}
	objects = append(objects, tags...)
	return objects[:min(len(objects), mostRefs)]
}

// looseRefs is each ref file under the folder, links not followed: at most mostRefs of them beside the tags, and mostRefs tags.
func (a agentRepo) looseRefs(ctx context.Context, folder string) []namedRef {
	var refs []namedRef
	var counted refCount
	_ = fs.WalkDir(a.root.FS(), folder, func(name string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err == nil && entry.IsDir() && strings.Count(name, "/") >= mostRefDepth {
			return fs.SkipDir
		}
		if err != nil || !entry.Type().IsRegular() || !counted.room(name) {
			return nil
		}
		if text, ok := a.readPlain(name, mostRef); ok {
			if object := objectName(strings.TrimSpace(string(text))); object != "" {
				refs = append(refs, namedRef{name: name, object: object})
				counted.add(name)
			}
		}
		return nil
	})
	return refs
}

// refCount is how many tags, and how many other refs, have been noted, each up to mostRefs.
type refCount struct{ tags, others int }

func (c *refCount) room(name string) bool {
	if strings.HasPrefix(name, "refs/tags/") {
		return c.tags < mostRefs
	}
	return c.others < mostRefs
}

func (c *refCount) add(name string) {
	if strings.HasPrefix(name, "refs/tags/") {
		c.tags++
	} else {
		c.others++
	}
}

// fetched is every commit a fetch left a name for: the remote-tracking branches, loose and packed, and FETCH_HEAD.
func (a agentRepo) fetched(ctx context.Context) []string {
	var objects []string
	if table, ok := a.reftable(ctx); ok {
		objects = firstRefs(table.refs, "refs/remotes/")
	} else {
		objects = firstRefs(append(a.looseRefs(ctx, "refs/remotes"), a.packedRefs()...), "refs/remotes/")
	}
	forMerge, rest := a.fetchHeadsMarked()
	return append(append(objects, forMerge...), rest...)
}

// headsForMerge is each commit the last fetch marked for merging, as it marks the branch the current one follows, or each it was
// asked for.
func (a agentRepo) headsForMerge() []string {
	forMerge, _ := a.fetchHeadsMarked()
	return forMerge
}

// fetchHeadsMarked is each commit the last fetch wrote to FETCH_HEAD, once, those it marked for merging apart from the rest.
func (a agentRepo) fetchHeadsMarked() (forMerge, rest []string) {
	text, ok := a.readPlain("FETCH_HEAD", mostRefsFile)
	if !ok {
		return nil, nil
	}
	seen := map[string]bool{}
	eachLine(text, func(line []byte) {
		first, after, _ := bytes.Cut(line, []byte("\t"))
		object := objectName(string(first))
		if object == "" || seen[object] {
			return
		}
		seen[object] = true
		if mark, _, _ := bytes.Cut(after, []byte("\t")); string(mark) == "not-for-merge" {
			rest = append(rest, object)
		} else {
			forMerge = append(forMerge, object)
		}
	})
	return forMerge, rest
}

// fetchedSource says whether a merge given name took in what was fetched: a remote-tracking branch, or FETCH_HEAD, which git logs
// by its commit's name. A merge of a commit by its name counts only while FETCH_HEAD still names it, as the agent may merge its own
// commit so. A local branch's commits are the agent's own unless a fetch names them.
func (a agentRepo) fetchedSource(name string, fetchHeads map[string]bool) bool {
	switch {
	case name == "FETCH_HEAD" || fetchHeads[name]:
		return true
	case strings.HasPrefix(name, "refs/remotes/") || strings.HasPrefix(name, "remotes/"):
		return true
	}
	return a.resolve("ref: refs/remotes/"+name) != ""
}

// fetchHeadSet is each commit FETCH_HEAD names.
func (a agentRepo) fetchHeadSet() map[string]bool {
	forMerge, rest := a.fetchHeadsMarked()
	heads := map[string]bool{}
	for _, head := range append(forMerge, rest...) {
		heads[head] = true
	}
	return heads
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
func (a agentRepo) objects(ctx context.Context) (string, bool) {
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
		if err != nil || ctx.Err() != nil || !ownEntry(entry) {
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

// findPacked is the commit packed-refs gives a ref, found in the file's text without listing its refs, for a repository that shares a
// budget of bytes read: the file is read once for the ref, and what it cost is taken from the budget.
func (a agentRepo) findPacked(ref string) string {
	if *a.packedBudget <= 0 {
		return ""
	}
	text, ok := a.readPlain("packed-refs", mostRefsFile)
	if !ok {
		return ""
	}
	*a.packedBudget -= int64(len(text))
	end := bytes.Index(text, []byte(" "+ref+"\n"))
	if end < 0 && bytes.HasSuffix(text, []byte(" "+ref)) {
		end = len(text) - len(ref) - 1
	}
	if end < 0 {
		return ""
	}
	start := bytes.LastIndexByte(text[:end], '\n') + 1
	return objectName(string(text[start:end]))
}

// fetchedBeforeCommit is each commit the last fetch marked for merging, when the agent made a commit after that fetch, as a squash
// merge of what it fetched is, and the first such commit; else none. A fetch alone, after the agent's last commit, merged nothing.
func (a agentRepo) fetchedBeforeCommit(made []madeCommit) ([]string, string) {
	info, err := a.root.Lstat("FETCH_HEAD")
	if err != nil {
		return a.headsForMerge(), ""
	}
	for _, each := range made {
		if a.madeAfter(info.ModTime(), each.at, each.commit) {
			return a.headsForMerge(), each.commit
		}
	}
	return nil, ""
}

// madeAfter is whether the commit, made at second made, was written after the moment fetched. The log's clock is in seconds, so
// within that second the commit's own file says; a commit with no file of its own is taken as made before.
func (a agentRepo) madeAfter(fetched time.Time, made int64, commit string) bool {
	if made != fetched.Unix() {
		return made > fetched.Unix()
	}
	if len(commit) < 4 {
		return false
	}
	info, err := a.root.Lstat("objects/" + commit[:2] + "/" + commit[2:])
	return err == nil && info.ModTime().After(fetched)
}
