package web

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/getlatentic/gusto/internal/apitoken"
	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/quota"
	"github.com/getlatentic/gusto/internal/tasks"
)

// The routes below are a person's own work as JSON, for the helper on their computer, an editor and a tray. They are
// reached with the token the device flow gives, which acts as the person, and each answers about that person's own
// objects: somebody else's is answered as a missing one, as the pages do.

// asPerson guards a route a person's token reaches. A shared password, or any token that does not act as a person, is
// refused, since these routes are about somebody.
func (s *Server) asPerson(next http.HandlerFunc) http.HandlerFunc {
	return s.sent(apitoken.Work, func(w http.ResponseWriter, r *http.Request) {
		if personOf(r) == "" {
			http.NotFound(w, r)
			return
		}
		next(w, r)
	})
}

// threadWithTurns is a conversation and what was said in it, each turn the task it was.
type threadWithTurns struct {
	instance.Thread
	Said []tasks.Record `json:"said"`
}

func (s *Server) instancesJSON(w http.ResponseWriter, r *http.Request) {
	own := s.ownInstances(r, s.instances.List())
	if own == nil {
		own = []instance.Instance{}
	}
	answerJSON(w, http.StatusOK, own)
}

func (s *Server) instanceJSON(w http.ResponseWriter, r *http.Request) {
	held, found := s.ownProject(w, r)
	if !found {
		return
	}
	answerJSON(w, http.StatusOK, map[string]any{"instance": held, "threads": s.threadsOf(held.ID)})
}

func (s *Server) threadsJSON(w http.ResponseWriter, r *http.Request) {
	held, found := s.ownProject(w, r)
	if !found {
		return
	}
	answerJSON(w, http.StatusOK, s.threadsOf(held.ID))
}

// threadsOf is an instance's conversations, an empty list and not null when it has none.
func (s *Server) threadsOf(id string) []instance.Thread {
	if threads := s.instances.Threads(id); threads != nil {
		return threads
	}
	return []instance.Thread{}
}

func (s *Server) threadJSON(w http.ResponseWriter, r *http.Request) {
	held, found := s.ownProject(w, r)
	if !found {
		return
	}
	thread, found := s.instances.Thread(held.ID, r.PathValue("thread"))
	if !found {
		http.NotFound(w, r)
		return
	}
	said := []tasks.Record{}
	for _, id := range thread.Turns {
		if record, ok := s.index.Get(id); ok {
			said = append(said, record)
		}
	}
	answerJSON(w, http.StatusOK, threadWithTurns{Thread: thread, Said: said})
}

// syncedFile is one file of an agent's folder as a helper needs it to keep a copy.
type syncedFile struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	// ModifiedNs is the time to the nanosecond, which is what tells a file that changed within a second.
	ModifiedNs int64 `json:"modifiedNs"`
}

// mostFiles bounds one listing. A folder a build ran in can hold hundreds of thousands, and a copy of one is not the
// helper's task: it says the list was cut, and ignore rules are what keep it short.
const mostFiles = 50000

// filesJSON lists the regular files of an agent's folder. A link is not followed or listed, and git's own directory is not
// part of the work.
func (s *Server) filesJSON(w http.ResponseWriter, r *http.Request) {
	held, found := s.sharedOr404(w, r)
	if !found {
		return
	}
	files, cut := folderFiles(s.instances.AgentFolder(held.ID))
	answerJSON(w, http.StatusOK, map[string]any{"files": files, "cut": cut})
}

// folderFiles is every file in a folder by path, leaving out git's own, and whether the listing stopped at mostFiles.
func folderFiles(root string) ([]syncedFile, bool) {
	files, cut := []syncedFile{}, false
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case strings.EqualFold(entry.Name(), ".git"):
			// A folder, or the file a worktree or a submodule keeps there, in any letter case.
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case !entry.Type().IsRegular():
			return nil
		case len(files) >= mostFiles:
			cut = true
			return fs.SkipAll
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		files = append(files, syncedFile{Path: filepath.ToSlash(relative), Size: info.Size(), Modified: info.ModTime().Unix(), ModifiedNs: info.ModTime().UnixNano()})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, cut
}

// fileBytes gives one file of an agent's folder whole, with ranges, resolved inside the folder as the viewer does.
func (s *Server) fileBytes(w http.ResponseWriter, r *http.Request) {
	held, found := s.sharedOr404(w, r)
	if !found {
		return
	}
	asked := filepath.Clean("/" + r.URL.Query().Get("path"))
	resolved, ok := resolveInFolder(s.instances.AgentFolder(held.ID), asked)
	if !ok {
		http.NotFound(w, r)
		return
	}
	file, err := openInside(resolved)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, strings.TrimPrefix(asked, "/"), info.ModTime(), file)
}

// newThreadJSON opens a conversation on one of the person's agents.
func (s *Server) newThreadJSON(w http.ResponseWriter, r *http.Request) {
	held, found := s.ownProject(w, r)
	if !found {
		return
	}
	var asked struct {
		Title string `json:"title"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&asked)
	title := strings.TrimSpace(asked.Title)
	if !within(title, mostTitle) {
		answerJSON(w, http.StatusBadRequest, map[string]string{"error": "a title is at most 120 characters"})
		return
	}
	thread, err := s.instances.NewThread(held.ID, title)
	if errors.Is(err, instance.ErrFull) {
		answerJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		answerJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	answerJSON(w, http.StatusCreated, thread)
}

// saidJSON is one turn said in a person's own thread. An Idempotency-Key makes a retry the same turn: the task the first
// send made is given back, with `already` true, and nothing is started.
func (s *Server) saidJSON(w http.ResponseWriter, r *http.Request) {
	held, found := s.ownProject(w, r)
	if !found {
		return
	}
	thread, found := s.instances.Thread(held.ID, r.PathValue("thread"))
	if !found {
		http.NotFound(w, r)
		return
	}
	key, err := requestID(r)
	if err != nil {
		answerJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var said struct {
		Said string `json:"said"`
		// Now makes this the next turn of the thread and stops the reply being written there. Running, when it is given, is the
		// reply the caller saw being written, which alone is stopped; "" says they saw none.
		Now     bool    `json:"now"`
		Running *string `json:"running"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&said) != nil || strings.TrimSpace(said.Said) == "" {
		answerJSON(w, http.StatusBadRequest, map[string]string{"error": `send {"said": "..."}: what to say in this thread`})
		return
	}
	record, already, note, err := s.sayIn(r, held, thread, strings.TrimSpace(said.Said), key, said.Now, seenOf(said.Running))
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, quota.ErrExceeded) {
			status = http.StatusTooManyRequests
		}
		answerJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	answer := map[string]any{"job": record.ID, "state": record.State, "already": already}
	if note != "" {
		answer["note"] = note
	}
	answerJSON(w, http.StatusAccepted, answer)
}

// seenOf is the reply a caller of the API saw being written, when it names one.
func seenOf(running *string) seenReply {
	if running == nil {
		return seenReply{}
	}
	return seenReply{named: true, id: *running}
}

// sayIn starts a turn for the person asking, and takes it up now when they ask, with a note when that was not done. A retried
// send is the turn it already made, left as it is.
func (s *Server) sayIn(r *http.Request, held instance.Instance, thread instance.Thread, said, key string, now bool, seen seenReply) (tasks.Record, bool, string, error) {
	record, already, err := s.startTurn(personOf(r), held, thread, said, key)
	if err != nil || already || !now {
		return record, already, "", err
	}
	return record, false, s.steer(r, record, personOf(r), seen), nil
}
