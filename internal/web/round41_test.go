package web

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/getlatentic/gusto/internal/apitoken"
	"github.com/getlatentic/gusto/internal/apps"
	"github.com/getlatentic/gusto/internal/changelog"
	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/signing"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func archivedRoom(t *testing.T) (*site, string) {
	here, id, _ := aRoomWithBob(t, &roomWork{})
	here.as(t, alice).ask(t, "POST", "/rooms/"+id+"/archive", url.Values{"archive": {"on"}})
	return here, id
}

func TestAnArchivedRoomTakesNoGuidelinesAndNoPeople(t *testing.T) {
	here, id := archivedRoom(t)
	mine := here.as(t, alice)
	before, _ := here.server.instances.Get(id)
	got := mine.ask(t, "POST", "/rooms/"+id+"/guidelines", url.Values{"guidelines": {"new rules"}})
	after, _ := here.server.instances.Get(id)
	if after.Guidelines != before.Guidelines {
		t.Errorf("guidelines of an archived room changed to %q (answered %d)", after.Guidelines, got.Code)
	}
	mine.ask(t, "POST", "/rooms/"+id+"/members", url.Values{"who": {"carol@example.com"}})
	mine.ask(t, "POST", "/rooms/"+id+"/members/remove", url.Values{"who": {bob}})
	again, _ := here.server.instances.Get(id)
	if len(again.Members) != len(before.Members) {
		t.Errorf("members of an archived room changed: %d -> %d", len(before.Members), len(again.Members))
	}
}

func TestAnArchivedRoomStartsNoTaskFromTheTaskRoute(t *testing.T) {
	here, id := archivedRoom(t)
	mine := here.as(t, alice)
	records := len(here.server.index.List())
	got := mine.ask(t, "POST", "/instances/"+id+"/tasks", url.Values{"brief": {"do it"}, "gate": {"true"}})
	if after := len(here.server.index.List()); after != records {
		t.Errorf("a task was started on an archived room: answered %d %s", got.Code, got.Header().Get("Location"))
	}
}

func TestAnArchivedRoomTakesNoRoutineAndRunsNone(t *testing.T) {
	here, id := archivedRoom(t)
	mine := here.as(t, alice)
	got := mine.ask(t, "POST", "/instances/"+id+"/routines", url.Values{"title": {"r"}, "prompt": {"do"}, "every": {"1"}})
	routines, _ := here.server.instances.Routines(id)
	if len(routines) != 0 {
		t.Errorf("a routine was added to an archived room (answered %d)", got.Code)
	}
}

func TestADueRoutineStartsNothingInAnArchivedRoom(t *testing.T) {
	here, id := archivedRoom(t)
	if _, err := here.server.instances.AddRoutine(id, instanceRoutine()); err != nil {
		t.Fatal(err)
	}
	records := len(here.server.index.List())
	here.server.StartDueRoutines(time.Now().Add(48 * time.Hour))
	if after := len(here.server.index.List()); after != records {
		t.Errorf("a routine started a turn in an archived room")
	}
}

func instanceRoutine() instance.Routine {
	return instance.Routine{Title: "r", Prompt: "do", Every: 1, Who: alice}
}

func TestAnArchivedRoomTakesNoAgentChange(t *testing.T) {
	here, id := archivedRoom(t)
	mine := here.as(t, alice)
	before, _ := here.server.instances.Get(id)
	extra := aCrewAgent(t, here, alice, "Nova", "other")
	mine.ask(t, "POST", "/rooms/"+id+"/members/add", url.Values{"agent": {extra.ID}})
	scout, _ := before.AgentCalled("Scout")
	mine.ask(t, "POST", "/rooms/"+id+"/agents/"+scout.ID+"/allowance", url.Values{"allowance": {"7"}})
	after, _ := here.server.instances.Get(id)
	if len(after.Agents) != len(before.Agents) {
		t.Errorf("agents of an archived room changed: %d -> %d", len(before.Agents), len(after.Agents))
	}
	if now, _ := after.AgentCalled("Scout"); now.AllowanceUSD != nil {
		t.Errorf("allowance of an archived room's agent changed: %v -> %v", scout.AllowanceUSD, *now.AllowanceUSD)
	}
	mine.ask(t, "POST", "/rooms/"+id+"/agents/"+scout.ID+"/remove", nil)
	gone, _ := here.server.instances.Get(id)
	if len(gone.Agents) < len(before.Agents) {
		t.Errorf("an agent was taken out of an archived room")
	}
}

func TestAnArchivedRoomTakesNoPersonChange(t *testing.T) {
	here, id := archivedRoom(t)
	mine := here.as(t, alice)
	before, _ := here.server.instances.Get(id)
	mine.ask(t, "POST", "/rooms/"+id+"/members/role", url.Values{"who": {bob}, "role": {"remove"}})
	after, _ := here.server.instances.Get(id)
	if len(after.Members) != len(before.Members) {
		t.Errorf("people of an archived room changed: %d -> %d", len(before.Members), len(after.Members))
	}
}

func tokenedRoom(t *testing.T) (*tokened, string, string) {
	here, id, _ := aRoomWithBob(t, &roomWork{})
	store, err := apitoken.Open(filepath.Join(t.TempDir(), "tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	here.server.UseTokens(store)
	ring := t.TempDir()
	key, err := signing.Generate(ring, "acme")
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := signing.OpenKeyring(ring)
	if err != nil {
		t.Fatal(err)
	}
	log, err := changelog.Open(filepath.Join(t.TempDir(), "changes.jsonl"), key, keyring)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	here.server.UseKeyring(keyring)
	here.server.UseChanges(log)
	made := &tokened{site: here, log: log, secrets: map[string]string{}}
	secret := signInADevice(t, made, alice)
	here.as(t, alice).ask(t, "POST", "/rooms/"+id+"/archive", url.Values{"archive": {"on"}})
	return made, id, secret
}

func TestAnArchivedRoomTakesNoThreadFromTheAPI(t *testing.T) {
	here, id, secret := tokenedRoom(t)
	before := len(here.server.instances.Threads(id))
	got := here.postAs(secret, "/api/instances/"+id+"/threads", `{"title":"another"}`)
	if after := len(here.server.instances.Threads(id)); after != before {
		t.Fatalf("a thread was opened on an archived room by the API: answered %d, threads %d -> %d", got.Code, before, after)
	}
}

func TestAnArchivedRoomTakesNoSayFromTheAPI(t *testing.T) {
	here, id, secret := tokenedRoom(t)
	thread := here.server.instances.Latest(id)
	records := len(here.server.index.List())
	got := here.postAs(secret, "/api/instances/"+id+"/threads/"+thread.ID+"/say", `{"said":"hello"}`)
	if after := len(here.server.index.List()); after != records {
		t.Fatalf("a turn was started in an archived room by the API: answered %d %s", got.Code, got.Body)
	}
}

func TestAnArchivedRoomSharesNoPage(t *testing.T) {
	here, id := archivedRoom(t)
	store, err := apps.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	here.server.UseApps(store, nil)
	got := here.as(t, alice).ask(t, "POST", "/instances/"+id+"/apps", url.Values{"preview": {"docs"}})
	if shared := here.server.appsOf(id); len(shared) != 0 {
		t.Fatalf("a page of an archived room was shared: answered %d %s", got.Code, got.Header().Get("Location"))
	}
}

// aZipWhoseRecordSaysOneEntry is a file whose end record counts entries in sixteen bits, as a zip's does, and says one, over a
// directory of 3*65536+1: the reader of a zip reads headers until one is bad and compares the count only modulo 65536.
func aZipWhoseRecordSaysOneEntry(t *testing.T) string {
	t.Helper()
	const entries = 3*65536 + 1
	var directory bytes.Buffer
	header := make([]byte, 46)
	copy(header, "PK\x01\x02")
	binary.LittleEndian.PutUint16(header[4:], 20) // made by
	binary.LittleEndian.PutUint16(header[6:], 20) // needed
	binary.LittleEndian.PutUint16(header[28:], 1) // name length
	for i := 0; i < entries; i++ {
		directory.Write(header)
		directory.WriteByte('a')
	}
	end := make([]byte, 22)
	copy(end, "PK\x05\x06")
	binary.LittleEndian.PutUint16(end[8:], 1)
	binary.LittleEndian.PutUint16(end[10:], 1)
	binary.LittleEndian.PutUint32(end[12:], uint32(directory.Len()))
	directory.Write(end)
	path := filepath.Join(t.TempDir(), "bomb.xlsx")
	if err := os.WriteFile(path, directory.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAZipThatSaysOneEntryButHoldsMoreThanMostPartsIsNotReadIntoMemory(t *testing.T) {
	path := aZipWhoseRecordSaysOneEntry(t)
	info, _ := os.Stat(path)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	readOffice(resolvedPath(t, path), ".xlsx")
	runtime.ReadMemStats(&after)
	if grown := after.TotalAlloc - before.TotalAlloc; grown > 8<<20 {
		t.Fatalf("reading a %d KB file allocated %d MB: its directory was read whole although mostParts is %d", info.Size()>>10, grown>>20, mostParts)
	}
}

// A turn that deleted every one of a great many files is viewed in time that grows with the files, not with their square.
func TestTheViewOfATurnThatDeletedManyFilesDoesNotCompareEachWithEach(t *testing.T) {
	const files = 60000
	names := make([]string, files)
	for i := range names {
		names[i] = fmt.Sprintf("generated/some/deep/folder/file-%06d.txt", i)
	}
	started := time.Now()
	view := viewOf(patchSummary{Names: names, Deleted: names}, nil, nil)
	if took := time.Since(started); took > time.Second {
		t.Fatalf("viewing a turn that deleted %d files took %v (%d previews)", files, took, len(view.Previews))
	}
}
