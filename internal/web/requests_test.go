package web

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/usage"
)

type requestsJSON struct {
	Base     string
	Requests *struct {
		Rows []struct {
			ID, Outcome, Person, Title, SessionHref, Record, Cost, Took, Cause, Error, Refused, Cached string
			Status                                                                                     int
		}
		Outcomes []struct {
			Label, Href string
			Current     bool
		}
		Filtered            bool
		Clear, Next, Export string
		Live                string
	}
}

func requestsAt(t *testing.T, here dataReader, path string) requestsJSON {
	t.Helper()
	var page requestsJSON
	here.data(t, path, &page)
	return page
}

// endings are a call of each way a call ends, at hours apart so the newest is the refused one.
func endings() []usage.Row {
	limited := aCall("task-429", 0, "s-429", bob, 1)
	limited.Status = 429
	cut := aCall("task-cut", 0, "s-cut", alice, 2)
	cut.Status, cut.Error, cut.InputTokens, cut.OutputTokens, cut.USD = 0, "read: connection reset by peer", nil, nil, nil
	capped := aCall("task-cap", 0, "s-cap", alice, 3)
	capped.Status, capped.Refused = 402, "team"
	return []usage.Row{aCall("task-ok", 0, "s-ok", alice, 0), limited, cut, capped}
}

func TestTheRequestLogListsEveryCallTheNewestFirstWithWhyItFailed(t *testing.T) {
	here, _ := withUsage(t, endings()...)
	view := requestsAt(t, here, "/admin/requests").Requests
	if view == nil || len(view.Rows) != 4 {
		t.Fatalf("the log was %+v", view)
	}
	order := []string{view.Rows[0].ID, view.Rows[1].ID, view.Rows[2].ID, view.Rows[3].ID}
	if strings.Join(order, " ") != "task-cap:0 task-cut:0 task-429:0 task-ok:0" {
		t.Errorf("the order was %v", order)
	}
	capped, cut, limited, ok := view.Rows[0], view.Rows[1], view.Rows[2], view.Rows[3]
	if capped.Outcome != "refused" || !strings.Contains(capped.Cause, "team's monthly budget") {
		t.Errorf("a refused call read %+v", capped)
	}
	if cut.Outcome != "failed" || cut.Error != "read: connection reset by peer" || !strings.Contains(cut.Cause, "never got an answer") || cut.Cost != "no price" {
		t.Errorf("a cut call read %+v", cut)
	}
	if limited.Outcome != "failed" || !strings.Contains(limited.Cause, "limiting how fast") {
		t.Errorf("a rate-limited call read %+v", limited)
	}
	if ok.Outcome != "ok" || ok.Cause != "" || ok.Cost != "$0.2500" || ok.Took != "900 ms" || ok.Cached != "400" ||
		ok.SessionHref != "/admin/usage/s-ok" || ok.Record != "/jobs/task-ok" {
		t.Errorf("an answered call read %+v", ok)
	}
	if view.Live != "" {
		t.Errorf("a server with no feed offered one: %q", view.Live)
	}
}

func TestTheRequestLogKeepsTheCallsOfOneOutcomeAndTheExportFollows(t *testing.T) {
	here, _ := withUsage(t, endings()...)
	for outcome, want := range map[string]string{"ok": "task-ok:0", "failed": "task-cut:0 task-429:0", "refused": "task-cap:0"} {
		view := requestsAt(t, here, "/admin/requests?outcome="+outcome).Requests
		var got []string
		for _, row := range view.Rows {
			got = append(got, row.ID)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s kept %v", outcome, got)
		}
		if view.Filtered || view.Clear != "/admin/requests?outcome="+outcome || !strings.Contains(view.Export, "outcome="+outcome) {
			t.Errorf("%s: filtered %v, clear %q, export %q", outcome, view.Filtered, view.Clear, view.Export)
		}
	}
	if lines := records(t, here.call("GET", "/api/usage.csv?outcome=failed", here.secrets["finance"])); len(lines) != 3 {
		t.Errorf("the export of failed calls held %d", len(lines)-1)
	}
	if got := here.ask(t, "GET", "/app/api/admin/requests?outcome=maybe", nil); got.Code != http.StatusBadRequest {
		t.Errorf("an unknown outcome answered %d", got.Code)
	}
}

func TestTheRequestLogPagesByCursor(t *testing.T) {
	var rows []usage.Row
	for i := range 7 {
		rows = append(rows, aCall("task", i, "s", alice, i))
	}
	here, _ := withUsage(t, rows...)
	seen := 0
	path := "/admin/requests?limit=3"
	for path != "" && seen < 20 {
		view := requestsAt(t, here, path).Requests
		seen += len(view.Rows)
		path = view.Next
	}
	if seen != 7 {
		t.Errorf("the pages held %d of 7 calls", seen)
	}
}

func TestAPersonsTokenReadsOnlyTheirOwnRequestsAndNeverTheLiveWord(t *testing.T) {
	here, _ := withUsage(t, secretsOfBob()...)
	here.server.SetUsageFeed(usage.NewFeed())
	hers := here.as(t, alice)
	if got := hers.ask(t, "GET", "/api/usage/requests", nil); got.Code != http.StatusOK || len(leaks(got.Body.String())) > 0 {
		t.Errorf("alice's requests answered %d and showed %v", got.Code, leaks(got.Body.String()))
	}
	if got := hers.ask(t, "GET", requestsLive, nil); got.Code != http.StatusNotFound {
		t.Errorf("the live word answered alice %d", got.Code)
	}
}

func TestAnOpenLogHearsEachWriteAtMostOnceAGap(t *testing.T) {
	here, _ := withUsage(t)
	feed := usage.NewFeed()
	here.server.SetUsageFeed(feed)
	was := liveGap
	liveGap = 50 * time.Millisecond
	t.Cleanup(func() { liveGap = was })
	if view := requestsAt(t, here, "/admin/requests").Requests; view.Live != requestsLive {
		t.Fatalf("the log offered no live word: %q", view.Live)
	}

	server := httptest.NewServer(here.server.Handler())
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, "GET", server.URL+requestsLive, nil)
	request.Header.Set("Authorization", "Bearer "+here.secrets["finance"])
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	lines := bufio.NewScanner(answer.Body)
	next := func() string {
		for lines.Scan() {
			if event, found := strings.CutPrefix(lines.Text(), "event: "); found {
				return event
			}
		}
		return ""
	}
	if got := next(); got != "ready" {
		t.Fatalf("the first event was %q", got)
	}
	for range 3 {
		feed.Tell()
	}
	if got := next(); got != "written" {
		t.Fatalf("a write was told as %q", got)
	}
	feed.Tell()
	if got := next(); got != "written" {
		t.Fatalf("a later write was told as %q", got)
	}

	ended := make(chan string, 1)
	go func() { ended <- next() }()
	if err := here.server.CloseLive(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-ended:
		if got != "" {
			t.Errorf("after the shutdown began the log heard %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an open log kept the shutting server waiting")
	}
}

func TestACallCutOffAfterItsAnswerBeganSaysSo(t *testing.T) {
	cut := causeOf(usage.Row{Status: 200, Error: "unexpected EOF"})
	if !strings.Contains(cut, "cut off") || strings.Contains(cut, "refused") {
		t.Errorf("a call cut off mid-answer read %q", cut)
	}
	if limited := causeOf(usage.Row{Status: 429, Error: "the model answered 429: slow down"}); !strings.Contains(limited, "limiting how fast") {
		t.Errorf("a translated 429 read %q", limited)
	}
}
