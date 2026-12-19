// Package task is the directory a run happens in, and the spec at its root.
//
// Every part of a run reads and writes this one directory, and nothing else
// passes between them. That is what makes a runner replaceable: hand the same
// directory to a managed fleet, to a container in the customer's own account,
// or to a laptop, and the work is the same.
package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/getlatentic/gusto/internal/atomicfile"
)

// Sensitivity is how sensitive the code in a task is. A runner says whose
// machine it is, and the two are matched before anything starts.
type Sensitivity string

const (
	Public     Sensitivity = "public"
	Internal   Sensitivity = "internal"
	Restricted Sensitivity = "restricted"
)

// Known reports whether this is a label the rules understand.
//
// An unknown label must never read as "not restricted". The rules ask whether a
// task is restricted, so `secret`, `confidential` or `Restricted` would each
// switch off the one rule this platform enforces, silently, by a typo.
func (s Sensitivity) Known() bool {
	switch s {
	case Public, Internal, Restricted:
		return true
	}
	return false
}

// Budget is what a task may spend before a runner stops it.
//
// USD is a cap on what the task's calls to a model may cost, counted at the
// proxy. Nil is no cap, and zero allows nothing, so leaving it out can never
// be mistaken for a cap of nothing or the other way round.
type Budget struct {
	Turns   int      `json:"turns"`
	Seconds int      `json:"seconds"`
	USD     *float64 `json:"usd,omitempty"`
	// MonthUSD is what a room's agent may spend in that room in a calendar month, all its turns together: the allowance its
	// owner gave the room.
	MonthUSD *float64 `json:"monthUsd,omitempty"`
}

// Spec carries a brief, not a prompt. The brief is input to an agent, and a
// field that passed a prompt straight through would make this a proxy for
// somebody else's model account.
//
// Version is the format of job.json. A file without one is version 1.
type Spec struct {
	Version int      `json:"version"`
	Brief   string   `json:"brief"`
	Repo    string   `json:"repo"`
	Ref     string   `json:"ref"`
	Check   []string `json:"gate,omitempty"`
	Harness string   `json:"harness"`
	Model   string   `json:"model,omitempty"`
	// Session names the instance this task is a turn on: the computer whose
	// working folder it mounts instead of cloning. Thread names the conversation on
	// that instance, and Remembered is the agent's own name for that
	// conversation, handed back so it resumes rather than restarts.
	Session string `json:"session,omitempty"`
	Thread  string `json:"thread,omitempty"`
	// Dir is the folder of the working folder the agent works in, from the team's root: a turn that was asked to work in one folder
	// of the agent's computer starts there. It is empty for the root.
	Dir        string `json:"dir,omitempty"`
	Remembered string `json:"remembered,omitempty"`
	// Agent is the room agent this turn is for, so what it calls the conversation is kept as its own.
	Agent       string      `json:"agent,omitempty"`
	Sensitivity Sensitivity `json:"sensitivity"`
	Budget      Budget      `json:"budget"`
	// Person is who asked for the task, whose own monthly budget it counts against.
	Person string `json:"person,omitempty"`
	// Team is the team of the organization the task is in, and empty for the first. Only its members reach the task.
	Team string `json:"workspace,omitempty"`
	// Setup is what the agent was configured with beyond its adapter: the
	// skills it was given and the MCP servers it may call.
	Setup *Setup `json:"setup,omitempty"`
}

// Setup names a configuration and what was in it. Only names are here,
// because job.json is a record anyone with the run can read, and a server's
// definition can carry a token. The definitions themselves travel beside the
// task, in the directory Setup names.
type Setup struct {
	Name    string   `json:"name"`
	Skills  []string `json:"skills,omitempty"`
	Servers []string `json:"servers,omitempty"`
	// Gateway is the servers the task reaches only through the gateway, which holds their addresses and credentials. The
	// agent is given one server for all of them.
	Gateway []string `json:"gateway,omitempty"`
	// Integrations is each integration the task was given skills or servers from, and the version of it: what was turned on when
	// the task started.
	Integrations []IntegrationUse `json:"integrations,omitempty"`
	// Connectors is the apps the task's asker had signed in to with their own account, which the gateway calls as them.
	Connectors []string `json:"connectors,omitempty"`
}

// IntegrationUse is one version of an integration a task ran with.
type IntegrationUse struct {
	Name string `json:"name"`
	// Version is the fingerprint of the files, and Label the version the plugin calls itself.
	Version string `json:"version"`
	Label   string `json:"label,omitempty"`
	// Commit is where a version fetched from git was pinned.
	Commit string `json:"commit,omitempty"`
}

// named is what a skill or a server may be called: lower case, digits and
// hyphens, as the Agent Skills format asks, and never a path.
var named = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Named says whether a name can be a skill's or a server's.
func Named(name string) bool { return named.MatchString(name) }

// Server is one MCP server as the deployment declares it: a program the box
// runs, or an address it calls.
type Server struct {
	Name    string            `json:"name"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Dir is a task directory.
type Dir string

func (d Dir) Path() string            { return string(d) }
func (d Dir) Spec() string            { return filepath.Join(string(d), "job.json") }
func (d Dir) WorkingFolder() string   { return filepath.Join(string(d), "workspace") }
func (d Dir) Out() string             { return filepath.Join(string(d), "out") }
func (d Dir) OutFile(n string) string { return filepath.Join(d.Out(), n) }

// PlainOut says whether out/n is a plain file. An agent that can write out/
// (a runner with no agent user to hand the work to) can leave a link there, and
// a page that opens it would show whatever it points at, or wait on a pipe for
// ever; so what the server shows of a task's record is read only when it is a
// file and not a link.
func (d Dir) PlainOut(n string) bool {
	if info, err := os.Lstat(d.Out()); err != nil || !info.IsDir() {
		return false
	}
	info, err := os.Lstat(d.OutFile(n))
	return err == nil && info.Mode().IsRegular()
}

// OpenOut opens out/n to read when it is a plain file, checked on the file opened, so what PlainOut said cannot have been swapped
// since for a pipe that would hold the reader. A link out of out/ is refused.
func (d Dir) OpenOut(n string) (*os.File, error) {
	root, err := d.outRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.OpenFile(n, os.O_RDONLY|readFlags, 0)
	if err != nil {
		return nil, err
	}
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("out/%s is not a plain file", n)
	}
	return file, nil
}

// ErrOutTooLarge is what ReadOut says of a file larger than the reader allows.
var ErrOutTooLarge = errors.New("the file is larger than may be read")

// ReadOut reads out/n whole, as OpenOut opens it, when it is at most most bytes: an agent that can write out/ can leave a file of
// any size there.
func (d Dir) ReadOut(n string, most int64) ([]byte, error) {
	text, skipped, err := d.readOut(n, most)
	if err == nil && skipped > 0 {
		return nil, ErrOutTooLarge
	}
	return text, err
}

// ReadOutEnd reads the last most bytes of out/n, as OpenOut opens it, and how many bytes before them it left unread.
func (d Dir) ReadOutEnd(n string, most int64) (text []byte, skipped int64, err error) {
	return d.readOut(n, most)
}

// readOut reads the last most bytes of out/n into a buffer of their size, and says how many bytes came before them.
func (d Dir) readOut(n string, most int64) ([]byte, int64, error) {
	file, err := d.OpenOut(n)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	skipped := max(info.Size()-most, 0)
	text := make([]byte, info.Size()-skipped)
	read, err := file.ReadAt(text, skipped)
	if err != nil && err != io.EOF {
		return nil, 0, err
	}
	return text[:read], skipped, nil
}

// CreateOut makes out/n afresh for the runner to write. An agent that can write out/ can leave a link, a pipe or a folder at the
// name, which the runner would write through, wait on, or fail at; whatever is there is removed first and the file is made new,
// so it is neither followed nor waited on. out/ itself must be a folder.
func (d Dir) CreateOut(n string) (*os.File, error) {
	root, err := d.writableOutRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	// A process of the agent's still writing into out/ may put the name back between the removal and the open, so the pair is tried
	// again a few times.
	for range 5 {
		if err := removeAll(root, n); err != nil {
			return nil, err
		}
		file, err := root.OpenFile(n, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, fs.ErrExist) {
			return file, err
		}
	}
	return nil, fmt.Errorf("%s keeps being made again", d.OutFile(n))
}

// PublishOut puts out/from in place as out/to, whole and at once, so a reader finds the old file, no file, or the new one, and never
// one that is still being written. Whatever is at out/to is replaced, and nothing is followed.
func (d Dir) PublishOut(from, to string) error {
	root, err := d.writableOutRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	if err := removeAll(root, to); err != nil {
		return err
	}
	return root.Rename(from, to)
}

// PartSuffix ends the name a file of out/ is written under until it is whole: out/n.part is put in place as out/n (PublishOut). A
// file with this ending is the runner's own and unfinished, and is not part of the record.
const PartSuffix = ".part"

// IsPart says a name in out/ is a file still being written.
func IsPart(name string) bool { return strings.HasSuffix(name, PartSuffix) }

// WriteOut writes out/n afresh, as CreateOut makes it, and puts it in place whole, so a reader finds the old file, no file, or the
// new one, and never one that is empty or half written.
func (d Dir) WriteOut(n string, data []byte) error {
	file, err := d.CreateOut(n + PartSuffix)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = d.PublishOut(n+PartSuffix, n)
	}
	if err != nil {
		d.RemoveOut(n + PartSuffix)
	}
	return err
}

// RemoveOut removes whatever is at out/n, not following a link.
func (d Dir) RemoveOut(n string) error {
	root, err := d.writableOutRoot()
	if err != nil {
		return err
	}
	defer root.Close()
	return removeAll(root, n)
}

// removeAll removes whatever is at n in root. A folder an agent left there with no permissions to be removed is given them first, as
// the agent that left it could give them itself.
func removeAll(root *os.Root, n string) error {
	err := root.RemoveAll(n)
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	allowTree(root, n, 0)
	err = root.RemoveAll(n)
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	// A tree too deep or too wide to be given its permissions is moved aside, so the name is free for the record; it is the agent's
	// own, and goes with the task's folder.
	return root.Rename(n, ".removed-"+strconv.FormatInt(time.Now().UnixNano(), 36))
}

// mostRemovedDepth and mostRemovedEntries bound how far allowTree goes into a folder it is to remove.
const (
	mostRemovedDepth   = 512
	mostRemovedEntries = 65536
)

// allowTree gives the owner every permission on a folder and the folders in it.
func allowTree(root *os.Root, name string, depth int) {
	if info, err := root.Lstat(name); err != nil || !info.IsDir() || depth > mostRemovedDepth {
		return
	}
	_ = root.Chmod(name, 0o700)
	sub, err := root.OpenRoot(name)
	if err != nil {
		return
	}
	defer sub.Close()
	dir, err := sub.Open(".")
	if err != nil {
		return
	}
	defer dir.Close()
	entries, _ := dir.ReadDir(mostRemovedEntries)
	for _, entry := range entries {
		if entry.IsDir() {
			allowTree(sub, entry.Name(), depth+1)
		}
	}
}

func (d Dir) outRoot() (*os.Root, error) {
	task, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, err
	}
	defer task.Close()
	if info, err := task.Lstat("out"); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", d.Out())
	}
	return task.OpenRoot("out")
}

// writableOutRoot is outRoot for the runner to write in. An agent that can write beside out/ may have put a link or a file in its
// place, or taken its permissions away; the runner owns the record, so the link or file is removed (not followed) and a folder is
// made, and a folder is given its owner's permissions back. Every step goes through the task's folder, which no link leaves, so a
// link swapped in between the steps leads nowhere outside the task.
func (d Dir) writableOutRoot() (*os.Root, error) {
	task, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, err
	}
	defer task.Close()
	info, err := task.Lstat("out")
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := task.Mkdir("out", 0o755); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("%s is not a folder", d.Out())
	case !info.IsDir():
		if err := task.Remove("out"); err != nil {
			return nil, err
		}
		if err := task.Mkdir("out", 0o755); err != nil {
			return nil, err
		}
	case info.Mode().Perm()&0o700 != 0o700:
		if err := task.Chmod("out", 0o755); err != nil {
			return nil, err
		}
	}
	return task.OpenRoot("out")
}

// SetupDir is where a task's skills and server definitions wait for the
// runner. It sits outside out/ and the working folder, so it is neither signed
// record nor in the bundle a reviewer downloads.
func (d Dir) SetupDir() string { return filepath.Join(string(d), "setup") }

func (d Dir) Make() error {
	if err := os.MkdirAll(d.WorkingFolder(), 0o755); err != nil {
		return err
	}
	return os.MkdirAll(d.Out(), 0o755)
}

// Read the spec, filling in what a person left out. A field this build does not
// know is ignored, so a task written after an additive change still runs; a
// version it does not know is refused.
func Read(d Dir) (Spec, error) {
	text, err := os.ReadFile(d.Spec())
	if err != nil {
		return Spec{}, err
	}
	var spec Spec
	if err := json.Unmarshal(text, &spec); err != nil {
		return Spec{}, err
	}
	if err := Readable("job.json", spec.Version, Version); err != nil {
		return Spec{}, err
	}
	spec = spec.withDefaults()
	if !spec.Sensitivity.Known() {
		return Spec{}, fmt.Errorf("%q is not a sensitivity this runner knows, so it cannot say what may leave", spec.Sensitivity)
	}
	if err := spec.Budget.Check(); err != nil {
		return Spec{}, err
	}
	return spec, nil
}

// spendable is whether a money cap, when there is one, is a number something can be spent under.
func spendable(cap *float64) bool {
	return cap == nil || !(*cap < 0 || math.IsNaN(*cap) || math.IsInf(*cap, 0))
}

// mostSeconds is the longest time budget a task takes: a year, far below what a duration holds.
const mostSeconds = 366 * 24 * 60 * 60

// Check refuses a money cap nothing could spend under. A negative cap would
// refuse every call and read, to whoever set it, like a typo that capped nothing.
func (b Budget) Check() error {
	if !spendable(b.USD) {
		return fmt.Errorf("a budget of $%.4f is not a cap anything can spend under", *b.USD)
	}
	if !spendable(b.MonthUSD) {
		return fmt.Errorf("a monthly allowance of $%.4f is not a cap anything can spend under", *b.MonthUSD)
	}
	if b.Seconds < 0 || b.Seconds > mostSeconds {
		return fmt.Errorf("a budget of %d seconds is not a time anything can run for: it is from 0 to %d", b.Seconds, mostSeconds)
	}
	if b.Turns < 0 {
		return fmt.Errorf("a budget of %d turns is not a number of turns", b.Turns)
	}
	return nil
}

func (s Spec) withDefaults() Spec {
	if s.Version == 0 {
		s.Version = Version
	}
	if s.Ref == "" {
		s.Ref = "HEAD"
	}
	if s.Sensitivity == "" {
		s.Sensitivity = Internal
	}
	if s.Budget.Turns == 0 {
		s.Budget.Turns = 40
	}
	if s.Budget.Seconds == 0 {
		s.Budget.Seconds = 900
	}
	return s
}

func (s Spec) Write(d Dir) error {
	text, err := json.MarshalIndent(s.withDefaults(), "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(d.Spec(), append(text, '\n'), 0o644)
}

// CleanDir is a folder of a working folder as a task may name it: relative to the working folder, with no way out of it. It says why when it is not.
func CleanDir(dir string) (string, error) {
	if dir == "" {
		return "", nil
	}
	if len(dir) > 240 || strings.ContainsAny(dir, "\\\x00\n\r") {
		return "", errors.New("that is not a folder in the agent's folder")
	}
	if strings.HasPrefix(dir, "/") {
		return "", errors.New("a folder in the agent's folder is named from its root, without a leading slash")
	}
	cleaned := path.Clean(dir)
	if cleaned == "." {
		return "", nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("a folder in the agent's folder cannot be outside it")
	}
	return cleaned, nil
}
