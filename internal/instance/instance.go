// Package instance is an agent with a folder.
//
// An instance is what a person picks from the catalog and keeps: an agent, the
// model it thinks with, and a folder that stays. A thread is one conversation
// with it, and an instance has as many as somebody wants to hold at once.
//
// The two are separate because they have different lifetimes. The folder and
// the agent's own data directory belong to the instance and outlive every
// conversation; what the agent remembers of a conversation belongs to the
// thread and is asked for again by name when that thread is resumed.
//
// Nothing here is a second way to run things. A turn is an ordinary task that
// mounts the instance's folder instead of cloning a repository, and it is
// queued, sandboxed, streamed and recorded exactly as any other task is.
package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/getlatentic/gusto/internal/repoaccess"
	"github.com/getlatentic/gusto/internal/roomlog"
)

// Instance is an agent and its folder: what an agent runs under and works in.
type Instance struct {
	ID string `json:"id"`
	// Title is what the people using it call it: the template's name, or one
	// they gave it.
	Title   string `json:"title,omitempty"`
	Harness string `json:"harness"`
	Model   string `json:"model,omitempty"`
	Repo    string `json:"repo,omitempty"`
	// Setup names the configuration every turn on this instance is given.
	Setup string `json:"setup,omitempty"`
	// Folder names a folder on somebody's computer that this instance's folder is kept the same as, by a key the desktop app
	// makes of the folder's path. The server never holds the path.
	Folder string `json:"folder,omitempty"`
	// Sensitivity is every turn's, so work that may not leave the building
	// never does, whichever thread it is said in.
	Sensitivity string `json:"sensitivity,omitempty"`
	Who         string `json:"who,omitempty"`
	// Team is the team of the organization the instance is in, and empty for the first. Only its members reach it.
	Team    string `json:"workspace,omitempty"`
	Started int64  `json:"startedAt"`
	// A room is an instance its people share, and its agents work in together. An instance that is not one has its owner and
	// the one agent Harness names.
	Room bool `json:"room,omitempty"`
	// Direct says the room is one person's own conversation with one agent, which lists apart from the rooms.
	Direct  bool     `json:"direct,omitempty"`
	Members []Member `json:"members,omitempty"`
	Agents  []Agent  `json:"agents,omitempty"`
	// Guidelines is what every agent in the room is told at the start of each turn, set by its admins.
	Guidelines string `json:"guidelines,omitempty"`
	// Archived is when the room was archived, in unix seconds, and zero while it is not. Nothing can be said in an archived room.
	Archived int64 `json:"archived,omitempty"`
}

// Store is every instance under one directory.
type Store struct {
	root  string
	guard sync.Mutex
	// directs is held across finding a person's own room with an agent and making it, so two clicks make one.
	directs sync.Mutex
	held    map[string]Instance
	threads map[string]map[string]Thread
	// rooms is each person's rooms, by address in lower case, kept by put and drop.
	rooms map[string]map[string]struct{}
	// events is each room's log of what happened in it, and watchers are told when one is added.
	events   *roomlog.Set
	watchers []func(room string)
	// bios is what the people of the rooms wrote of themselves.
	bios bios
	// gone is the ids of removed instances, whose directories are set aside, so that none is given out again.
	gone map[string]struct{}
}

func Open(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	store := &Store{
		root:    root,
		held:    map[string]Instance{},
		threads: map[string]map[string]Thread{},
		rooms:   map[string]map[string]struct{}{},
	}
	store.events = roomlog.NewSet(func(id string) string { return filepath.Join(store.Dir(id), eventsFile) }, roomlog.Options{})
	listing, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range listing {
		if !entry.IsDir() || hidden(entry.Name()) {
			continue
		}
		if err := store.load(filepath.Join(root, entry.Name())); err != nil {
			slog.Warn("a directory in the instances folder is not an instance and is left alone", "dir", entry.Name(), "error", err)
		}
	}
	store.gone = readGone(root)
	store.bios.held = readBios(root)
	return store, nil
}

func (s *Store) Root() string { return s.root }

// Dir is where an instance keeps everything that stays.
func (s *Store) Dir(id string) string { return filepath.Join(s.root, id) }

// AgentFolder is the directory an agent works in, across every thread.
func (s *Store) AgentFolder(id string) string { return filepath.Join(s.Dir(id), "workspace") }

// State is where an agent keeps its own memory. It is outside the folder
// because that is where agents put it: opencode keeps its sessions under its
// data directory, not beside the files it edits. Threads share it, and the
// agent tells them apart by the name each thread remembers.
func (s *Store) State(id string) string { return filepath.Join(s.Dir(id), "state") }

// AgentState is where one of a room's agents keeps its own memory. A room's agents run at the same time, so each has a folder
// of its own, and only that agent's turns, which go one at a time, write to it.
func (s *Store) AgentState(id, agent string) string {
	return filepath.Join(s.Dir(id), "agents", agent, "state")
}

// Merges is where a room keeps the files it is merging into its folder, on the same file system as the folder.
func (s *Store) Merges(id string) string { return filepath.Join(s.Dir(id), "merge") }

func (s *Store) threadsDir(id string) string { return filepath.Join(s.Dir(id), "threads") }

// StartedBy is how many agents the person started, rooms apart.
func (s *Store) StartedBy(who string) int {
	count := 0
	for _, held := range s.List() {
		if !held.Room && strings.EqualFold(held.Who, who) {
			count++
		}
	}
	return count
}

// Start makes an instance, and fills its folder from a repository when one
// is given. Cloning happens here rather than in a turn, so it happens once and
// so a repository credential stays outside the box with the agent.
//
// It opens the first conversation too, under the same guard as the instance
// itself, so nothing that lists instances ever sees one with nowhere to talk.
//
// The id is claimed rather than trusted: two instances started in the same
// minute from the same template are proposed the same one, and the second
// takes a numbered id instead of writing over the first.
func (s *Store) Start(proposed string, wanted Instance) (Instance, error) {
	id, err := s.claim(proposed)
	if err != nil {
		return Instance{}, err
	}
	wanted.ID = id
	wanted.Started = time.Now().Unix()
	if err := s.create(wanted); err != nil {
		// The directory is this call's own, made by claim, and nothing in it is anybody's work yet. Left behind it would hold
		// the id for ever, since a directory with no instance.json is not an instance.
		if cleared := os.RemoveAll(s.Dir(id)); cleared != nil {
			err = errors.Join(err, cleared)
		}
		return Instance{}, err
	}
	return wanted, nil
}

// create fills a claimed directory and makes the instance and its first conversation, writing both before either is held, so a
// failure leaves nothing in memory and nothing that lists as an instance.
func (s *Store) create(wanted Instance) error {
	id := wanted.ID
	for _, each := range []string{s.AgentFolder(id), s.State(id), s.threadsDir(id)} {
		if err := os.MkdirAll(each, 0o755); err != nil {
			return err
		}
	}
	if err := fill(s.AgentFolder(id), wanted.Repo); err != nil {
		return err
	}
	s.guard.Lock()
	defer s.guard.Unlock()
	if err := s.write(wanted); err != nil {
		return err
	}
	first := s.numbered(id, "", "")
	if err := s.writeThread(first); err != nil {
		return err
	}
	s.put(wanted)
	s.threads[id] = map[string]Thread{first.ID: first}
	return nil
}

// claim makes the instance's directory, which only one caller can do for any
// one id, so the id it returns is this caller's alone. An id that was removed is
// not given out again: the tasks it ran name it, and a new instance with it would
// be taken for the old one.
func (s *Store) claim(proposed string) (string, error) {
	for n := 1; ; n++ {
		id := proposed
		if n > 1 {
			id = fmt.Sprintf("%s-%d", proposed, n)
		}
		if s.wasRemoved(id) {
			continue
		}
		err := os.Mkdir(s.Dir(id), 0o755)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
}

func (s *Store) Get(id string) (Instance, bool) {
	s.guard.Lock()
	defer s.guard.Unlock()
	held, found := s.held[id]
	return held, found
}

// List is every instance, newest first.
func (s *Store) List() []Instance {
	s.guard.Lock()
	defer s.guard.Unlock()
	all := make([]Instance, 0, len(s.held))
	for _, held := range s.held {
		all = append(all, held)
	}
	sort.Slice(all, func(a, b int) bool { return all[a].Started > all[b].Started })
	return all
}

// SetModel points an instance at another model, from its next turn.
func (s *Store) SetModel(id, model string) error {
	s.guard.Lock()
	defer s.guard.Unlock()
	held, found := s.held[id]
	if !found {
		return fmt.Errorf("no instance called %s", id)
	}
	held.Model = model
	if err := s.write(held); err != nil {
		return err
	}
	s.put(held)
	return nil
}

// SetHarness points an instance that nothing has been said to at another agent. One that has been used is its conversations' and
// stays as it is, since what an agent remembers of them is its own.
func (s *Store) SetHarness(id, harness string) error {
	s.guard.Lock()
	defer s.guard.Unlock()
	held, found := s.held[id]
	if !found {
		return fmt.Errorf("no instance called %s", id)
	}
	for _, thread := range s.threads[id] {
		if len(thread.Turns) > 0 {
			return fmt.Errorf("%s has been used, so it keeps its agent", id)
		}
	}
	held.Harness = harness
	if err := s.write(held); err != nil {
		return err
	}
	s.put(held)
	return nil
}

func (s *Store) write(held Instance) error {
	return writeJSON(filepath.Join(s.Dir(held.ID), "instance.json"), held)
}

// load reads one instance directory, lifting one written before threads existed
// and mending one started before starting opened a conversation.
func (s *Store) load(dir string) error {
	held, err := readInstance(dir)
	if err != nil {
		if held, err = lift(dir); err != nil {
			return err
		}
	}
	threads, err := readThreads(filepath.Join(dir, "threads"), held.ID)
	if err != nil {
		return err
	}
	// A folder is a repository. One written before that was true becomes one
	// now rather than failing the next turn taken on it, which is what a
	// folder with nothing to diff against does.
	if err := repair(filepath.Join(dir, "workspace")); err != nil {
		return err
	}
	s.put(held)
	s.threads[held.ID] = threads
	s.mend(held.ID)
	return nil
}

func readInstance(dir string) (Instance, error) {
	text, err := os.ReadFile(filepath.Join(dir, "instance.json"))
	if err != nil {
		return Instance{}, err
	}
	var held Instance
	err = json.Unmarshal(text, &held)
	return held, err
}

// fill makes the folder a repository. With a repository named it is that
// one, cloned once here rather than in every turn, so a credential for it stays
// outside the box with the agent. With none it is an empty repository, because
// a turn says what it changed by diffing the folder, and a directory that is
// not a repository has nothing to diff against.
func fill(folder, repo string) error {
	if repo == "" {
		return run(folder, "init", "--quiet", ".")
	}
	forge, err := repoaccess.FromEnv()
	if err != nil {
		return err
	}
	if err := forge.Clone(context.Background(), repo, folder, "."); err != nil {
		return fmt.Errorf("that repository could not be cloned: %w", err)
	}
	return nil
}

// repair makes an existing folder a repository if it is not one already. A
// directory that is not there belongs to an instance that is not there either,
// and is left alone.
func repair(folder string) error {
	if _, err := os.Stat(folder); err != nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(folder, ".git")); err == nil {
		return nil
	}
	return run(folder, "init", "--quiet", ".")
}

func run(at string, args ...string) error {
	command := exec.Command("git", args...)
	command.Dir = at
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, output)
	}
	return nil
}
