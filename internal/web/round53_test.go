package web

import (
	"bytes"
	"fmt"
	"github.com/getlatentic/gusto/internal/instance"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A wide sheet whose first row names more than mostCellsInRow cells with words (a data export of 300 columns) ends the whole
// sheet at the first word past the limit: the row is never put in the rows, and neither is any row after it, so the page shows an
// empty table where the first 26 columns of every row could be shown.
func TestReview53WideRowOfWordsKeepsTheSheet(t *testing.T) {
	var row strings.Builder
	row.WriteString(`<row r="1">`)
	for column := 0; column < mostCellsInRow+40; column++ {
		fmt.Fprintf(&row, `<c t="inlineStr"><is><t>h%d</t></is></c>`, column)
	}
	row.WriteString(`</row><row r="2"><c r="A2" t="inlineStr"><is><t>Ada</t></is></c></row>`)
	rows, cut := sheetRows(strings.NewReader(`<worksheet><sheetData>`+row.String()+`</sheetData></worksheet>`), nil)
	if len(rows) != 2 || len(rows[0]) != mostColumns || rows[1][0] != "Ada" || !cut {
		t.Errorf("rows %d (cut %v); the first 26 columns of the rows were lost: %q", len(rows), cut, rows)
	}
}

// A routine's "every" is a number of hours the form takes as any integer. Its slot is worked out as hours*3600 in 64 bits, so a
// number that is large enough wraps to a negative span, and the routine is due at every look: a turn is started each minute
// of the server's life, at the person's cost, by a routine that was asked to run about once ever.
func TestReview53ARoutineEveryHugeNumberOfHoursIsNotDueAtEveryLook(t *testing.T) {
	huge := instance.Routine{Title: "Once", Prompt: "go", Every: int(^uint(0) >> 1)}
	if err := huge.Schedule(); err == nil {
		t.Errorf("a routine that runs every %d hours was taken, and is due at every look", huge.Every)
	}
}

// A message with files is all or nothing for a name with an @ (refused before any file is kept), but a file whose name cannot be
// kept (a dot file, a name too long for the disk) is found only when its turn comes: the files before it are already in the
// room's folder, the message is not sent, and sending it again keeps the same files again under numbered names.
func TestReview53AMessageWithAFileThatCannotBeKeptLeavesNoneOfItsFiles(t *testing.T) {
	work := &roomWork{}
	here, id, thread := aRoom(t, work, [2]string{"Scout", "fixture"})
	mine := here.as(t, alice)
	var sent bytes.Buffer
	form := multipart.NewWriter(&sent)
	form.WriteField("said", "@Scout read these")
	for _, name := range []string{"first.txt", ".env"} {
		part, _ := form.CreateFormFile("file", name)
		part.Write([]byte("x"))
	}
	form.Close()
	request := httptest.NewRequest("POST", thread+"/say", &sent)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.AddCookie(mine.cookie)
	answer := httptest.NewRecorder()
	mine.handler.ServeHTTP(answer, request)
	if !strings.Contains(answer.Header().Get("Location"), "refused") {
		t.Fatalf("the message was not refused: %d to %s", answer.Code, answer.Header().Get("Location"))
	}
	if _, err := os.Stat(filepath.Join(here.server.instances.AgentFolder(id), "first.txt")); err == nil {
		t.Error("first.txt was kept although the message it came with was refused")
	}
}

// A row of one word and many styled, empty cells (a formatted band) loses nothing, but its cells past mostCellsInRow set the cut
// flag as if they had: the viewer says that only part of the sheet is shown when everything in it is.
func TestReview53EmptyStyledCellsDoNotSayTheSheetWasCut(t *testing.T) {
	var row strings.Builder
	row.WriteString(`<row r="1"><c r="A1" t="inlineStr"><is><t>Name</t></is></c>`)
	for column := 0; column < mostCellsInRow+40; column++ {
		row.WriteString(`<c s="1"/>`)
	}
	row.WriteString(`</row>`)
	rows, cut := sheetRows(strings.NewReader(`<worksheet><sheetData>`+row.String()+`</sheetData></worksheet>`), nil)
	if len(rows) != 1 || rows[0][0] != "Name" {
		t.Fatalf("rows %q", rows)
	}
	if cut {
		t.Error("the sheet was said to be cut, and nothing in it was left out")
	}
}
