package web

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/getlatentic/gusto/internal/instance"
)

// A room's files are its folder, which everybody in the room shares. The room lists them in a panel beside its conversation, split
// as Kylon splits them: what its agents made, and what people added.

// roomFile is one file as the room's files panel lists it.
type roomFile struct {
	Path     string
	Name     string
	Folder   string
	Size     int64
	Modified int64
	// modifiedNs orders files changed within the same second.
	modifiedNs int64
}

// roomFileDay is the files changed on one day, newest first.
type roomFileDay struct {
	Day   string
	Files []roomFile
}

// sharedForWriting is the folder's agent or room for a request that changes its files, which an archived room refuses: it is kept
// as it was, and a notice of a file changed would be the one thing that still moved in its conversation.
func (s *Server) sharedForWriting(w http.ResponseWriter, r *http.Request) (instance.Instance, bool) {
	held, found := s.sharedOr404(w, r)
	if found && held.Archived != 0 {
		answerJSON(w, http.StatusConflict, map[string]string{"error": roomArchivedFilesWords})
		return held, false
	}
	return held, found
}

// roomFiles opens the room's folder as a page.
func (s *Server) roomFiles(w http.ResponseWriter, r *http.Request) {
	held, found := s.roomOf(w, r)
	if !found {
		return
	}
	http.Redirect(w, r, "/instances/"+held.ID+"/files?from="+threadPath(s.instances.Latest(held.ID)), http.StatusSeeOther)
}

// roomFilesData is a room's files for the panel beside its conversation, by who made them, newest day first.
func (s *Server) roomFilesData(w http.ResponseWriter, r *http.Request) {
	held, found := s.roomOf(w, r)
	if !found {
		return
	}
	thread := s.instances.Latest(held.ID)
	files, cut := folderFiles(s.instances.AgentFolder(held.ID))
	made := s.madeByAgents(thread)
	byAgents, byPeople := []roomFile{}, []roomFile{}
	for _, file := range files {
		shown := roomFile{Path: file.Path, Name: path.Base(file.Path), Folder: path.Dir(file.Path), Size: file.Size, Modified: file.Modified, modifiedNs: file.ModifiedNs}
		if made[file.Path] {
			byAgents = append(byAgents, shown)
		} else {
			byPeople = append(byPeople, shown)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	s.asJSON(w, map[string]any{
		"Room":     map[string]string{"ID": held.ID, "Title": held.Title},
		"From":     threadPath(thread),
		"ByAgents": filesByDay(byAgents, time.Now()),
		"ByPeople": filesByDay(byPeople, time.Now()),
		"Agents":   len(byAgents),
		"People":   len(byPeople),
		"Cut":      cut,
		"Archived": held.Archived != 0,
	})
}

// madeByAgents is every file a turn in the conversation changed.
func (s *Server) madeByAgents(thread instance.Thread) map[string]bool {
	made := map[string]bool{}
	for _, id := range thread.Turns {
		if record, found := s.index.Get(id); found {
			for _, name := range s.changed(record.Dir(s.index.Root())) {
				made[name] = true
			}
		}
	}
	return made
}

func filesByDay(files []roomFile, now time.Time) []roomFileDay {
	slices.SortFunc(files, func(a, b roomFile) int { return cmp.Compare(b.modifiedNs, a.modifiedNs) })
	var days []roomFileDay
	for _, file := range files {
		day := dayName(time.Unix(file.Modified, 0), now)
		if len(days) == 0 || days[len(days)-1].Day != day {
			days = append(days, roomFileDay{Day: day})
		}
		days[len(days)-1].Files = append(days[len(days)-1].Files, file)
	}
	return days
}

// mostUploads is how many files one upload may carry.
const mostUploads = 20

// uploadToRoom puts files somebody added into the room's folder, beside what is there, never over it.
func (s *Server) uploadToRoom(w http.ResponseWriter, r *http.Request) {
	held, found := s.roomOf(w, r)
	if !found {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, mostUploads*mostFileBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "the files could not be read: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()
	sent := r.MultipartForm.File["file"]
	if len(sent) == 0 || len(sent) > mostUploads {
		http.Error(w, fmt.Sprintf("send between 1 and %d files", mostUploads), http.StatusBadRequest)
		return
	}
	if _, status, err := s.keepUploads(r, held, sent); err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// keepUploads puts files somebody added into the room's folder, and gives the names they were kept under. When it cannot, it says
// which status to answer with.
func (s *Server) keepUploads(r *http.Request, held instance.Instance, sent []*multipart.FileHeader) ([]string, int, error) {
	if held.Archived != 0 {
		return nil, http.StatusConflict, errors.New(roomArchivedFilesWords)
	}
	root := s.instances.AgentFolder(held.ID)
	s.writing(held.ID).Lock()
	defer s.writing(held.ID).Unlock()
	// An upload never replaces a file, so it keeps no version for the turns; it waits only so a merge cannot put a file over it.
	done, err := s.holdFolder(r, root)
	if err != nil {
		return nil, http.StatusServiceUnavailable, fmt.Errorf("the room's folder is busy: %w", err)
	}
	defer done(true)
	// A message with files is kept whole or not at all: what can be refused is refused before any file is written, and files kept
	// when a later one fails are taken away again.
	for _, each := range sent {
		if each.Size > mostFileBytes {
			return nil, http.StatusRequestEntityTooLarge, fmt.Errorf("%s is too big", each.Filename)
		}
		if uploadName(each) == "" {
			return nil, http.StatusInternalServerError, fmt.Errorf("%s could not be kept: that name cannot be used", each.Filename)
		}
	}
	names := make([]string, 0, len(sent))
	for _, each := range sent {
		name, err := keepUpload(root, each)
		if err != nil {
			for _, kept := range names {
				os.Remove(filepath.Join(root, kept))
			}
			return nil, http.StatusInternalServerError, fmt.Errorf("%s could not be kept: %w", each.Filename, err)
		}
		names = append(names, name)
	}
	return names, 0, nil
}

// uploadName is the name an uploaded file would be kept under, or nothing when it cannot be kept.
func uploadName(sent *multipart.FileHeader) string {
	name := filepath.Base(strings.ReplaceAll(sent.Filename, "\\", "/"))
	if name == "." || name == "/" || strings.HasPrefix(name, ".") {
		return ""
	}
	return name
}

// keepUpload writes one uploaded file at the top of the folder under its own name, numbering the name when it is taken, and gives
// the name it was kept under.
func keepUpload(root string, sent *multipart.FileHeader) (string, error) {
	name := uploadName(sent)
	if name == "" {
		return "", fmt.Errorf("that name cannot be used")
	}
	full, err := freePath(root, name)
	if err != nil {
		return "", err
	}
	from, err := sent.Open()
	if err != nil {
		return "", err
	}
	defer from.Close()
	to, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o664)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(to, from); err != nil {
		to.Close()
		os.Remove(full)
		return "", err
	}
	matchOwner(full, root)
	return filepath.Base(full), to.Close()
}

// freePath is where a file of that name can go in the folder without replacing one: the name, or the name numbered.
func freePath(root, name string) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		full, err := folderPath(root, candidate)
		if err != nil {
			// A link at the name is a name that is taken.
			if _, linked := os.Lstat(filepath.Join(root, candidate)); linked == nil && errors.Is(err, errPath) {
				continue
			}
			return "", err
		}
		if _, err := os.Lstat(full); os.IsNotExist(err) {
			return full, nil
		}
	}
	return "", fmt.Errorf("too many files are called %s", name)
}
