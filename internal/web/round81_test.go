package web

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// removedFounder is a room whose founder alice was taken out by admin bob, with a file in the room's folder.
func removedFounder(t *testing.T) (*site, string, string) {
	t.Helper()
	work := &roomWork{}
	site, id, thread := aRoom(t, work, [2]string{"Scout", "fixture"})
	mine, his := site.as(t, alice), site.as(t, bob)
	mine.ask(t, "POST", "/rooms/"+id+"/members", url.Values{"who": {bob}, "role": {"admin"}})
	if got := his.ask(t, "POST", "/rooms/"+id+"/members/remove", url.Values{"who": {alice}}); got.Code != http.StatusSeeOther {
		t.Fatalf("taking alice out gave %d", got.Code)
	}
	if err := os.WriteFile(filepath.Join(site.server.instances.AgentFolder(id), "secret-plan.txt"), []byte("launch"), 0o644); err != nil {
		t.Fatal(err)
	}
	return site, id, thread
}

func TestReview81RemovedFounderListsRoomFolders(t *testing.T) {
	site, id, _ := removedFounder(t)
	mine := site.as(t, alice)
	for _, path := range []string{"/chat/folders?at=" + id, "/app/api/files?at=" + id,
		"/instances/" + id + "/files"} {
		got := mine.ask(t, "GET", path, nil)
		if got.Code == http.StatusOK {
			t.Errorf("%s: removed founder got %d: %.200s", path, got.Code, got.Body)
		}
	}
}

// A routine somebody added to a room keeps asking as them after they are taken out of it.
func TestReview81ARoutineOfAFounderTakenOutOfTheRoomStillRuns(t *testing.T) {
	work := &roomWork{}
	site, id, _ := aRoom(t, work, [2]string{"Scout", "fixture"})
	mine, his := site.as(t, alice), site.as(t, bob)
	mine.ask(t, "POST", "/rooms/"+id+"/members", url.Values{"who": {bob}, "role": {"admin"}})
	added := mine.ask(t, "POST", "/instances/"+id+"/routines", url.Values{"title": {"Nightly"}, "prompt": {"report"}, "every": {"1"}})
	t.Logf("adding a routine to a room: %d %s", added.Code, added.Header().Get("Location"))
	his.ask(t, "POST", "/rooms/"+id+"/members/remove", url.Values{"who": {alice}})
	site.server.StartDueRoutines(time.Now().Add(time.Hour))
	routines, _ := site.server.instances.Routines(id)
	for _, routine := range routines {
		if routine.Last != nil && routine.Last.Task != "" {
			t.Errorf("routine %s of a person taken out of the room started turn %s as %s", routine.ID, routine.Last.Task, routine.Who)
		}
	}
	if len(routines) == 0 {
		t.Skip("a room takes no routines")
	}
}
