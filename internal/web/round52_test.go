package web

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A Markdown file of the agent's, as large as the page shows (512 KB), is drawn by a Markdown reader whose time grows with the
// square of the length for runs of ">" (one level of quote per character), of "`a" and of "_a". Only "[" is capped
// (mostBrackets), so the page of such a file keeps a request busy for minutes.
func TestReview52HostileMarkdownFileIsDrawnInBoundedTime(t *testing.T) {
	site := open(t)
	site.signIn(t)
	id := strings.TrimPrefix(startedInstance(t, site), "/instances/")
	for name, text := range map[string]string{
		"quotes":    strings.Repeat(">", 128<<10),
		"backticks": strings.Repeat("`a", 128<<10),
		"unders":    strings.Repeat("_a", 128<<10),
	} {
		start := time.Now()
		site.server.replyIn(text, id, "", "/x")
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s: drawing %d KB of Markdown took %v; the time is not bounded by the length", name, len(text)>>10, took)
		}
	}
}

// A row that names more than mostCellsInRow cells is dropped whole when the cells past the limit are empty (a formatted band that
// Excel writes as one styled, empty cell for each column): its words in the first columns are lost and the sheet is not
// told it was cut, because the row is thrown away at its end and only a cell's words set the cut.
func TestReview52WideStyledRowKeepsItsWords(t *testing.T) {
	var row strings.Builder
	row.WriteString(`<row><c r="A1" t="inlineStr"><is><t>Name</t></is></c>`)
	for column := 1; column <= mostCellsInRow+40; column++ {
		fmt.Fprintf(&row, `<c s="1"/>`)
	}
	row.WriteString(`</row><row><c r="A2" t="inlineStr"><is><t>Ada</t></is></c></row>`)
	rows, cut := sheetRows(strings.NewReader(`<worksheet><sheetData>`+row.String()+`</sheetData></worksheet>`), nil)
	if len(rows) != 2 || len(rows[0]) == 0 || rows[0][0] != "Name" {
		t.Errorf("the header row's words were lost: rows %q (cut %v)", rows, cut)
	}
}
