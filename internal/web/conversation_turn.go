package web

import (
	"os"
	"strings"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/proxy"
	"github.com/getlatentic/gusto/pkg/spend"
	"github.com/getlatentic/gusto/pkg/task"
)

// turn is one thing said and what came back of it.
type turn struct {
	tasks.Record
	Said    string
	Replied string
	// Steps is what the harness did on the way to its reply, and Changed the
	// files it left different.
	Steps   []step
	Changed []string
	Deleted []string
	// Added and Removed are how many lines the turn's patch added and removed.
	Added, Removed int
	// LeftOut is how many files the whole difference changes that the turn's own changes leave out, as brought.
	LeftOut int
	// Files is how a conversation draws Changed: a card for each file, read from the agent's folder.
	Files *turnFiles
	// Previews are the folders among Changed that hold a page, which can be looked at.
	Previews []string
	// Spent is the proxy's count of what the turn's calls cost.
	Spent   spend.Tally
	Metered bool
	// Stopped is the harness's last words when the turn failed, which is the
	// reason as near as the record has one.
	Stopped string
	// Home is set when the person's kept home being full is why the turn did not run or was stopped.
	Home *fullHome
	// Capped is the spending limit that refused the turn's model, in the proxy's own words, when one did, and Limit the same
	// in a sentence for the people reading the turn.
	Capped *spend.Refusal
	Limit  string
	// Blocked is how many requests to other sites the proxy refused, and Refused
	// the sites they were for: the guarantee, shown where the work is rather than a page away.
	Blocked int
	Refused []blocked
	// Apps says whose connected apps a room turn could use, shown with its steps.
	Apps string
	roomTurn
}

// fullTurn is a turn as the page shows it, read from the turn's own directory.
func (s *Server) fullTurn(entry tasks.Record, ledger *spend.Ledger) turn {
	dir := entry.Dir(s.index.Root())
	shown := turn{Record: entry, Said: entry.Brief, Replied: said(dir), Steps: stepsOf(dir)}
	// The conversation shows what the turn wrote itself, without what a pull brought, and counts what that leaves out.
	patch := s.patches.summary(dir, turnPatchName(dir))
	shown.Changed, shown.Deleted, shown.Added, shown.Removed = patch.Names, patch.Deleted, patch.Added, patch.Removed
	if dir.PlainOut(runner.OwnPatch) {
		left, _ := againstWhole(patch, s.patches.summary(dir, "diff.patch"))
		shown.LeftOut = len(left)
	}
	shown.Previews = previewsOf(shown.Changed)
	shown.Spent, shown.Metered = spentBy(ledger, entry.ID)
	if entry.State == tasks.Failed || entry.State == tasks.Interrupted {
		shown.Stopped = stopped(dir)
		shown.Home = homeFullOf(dir)
	}
	if refusal, err := spend.Stopped(dir.OutFile("proxy.jsonl"), entry.Started); err == nil {
		shown.Capped = refusal
	}
	switch {
	case shown.Capped != nil && shown.Spent.Calls == 0:
		// The model was never asked, so what the agent said is only the refusal again.
		shown.Replied = ""
	case shown.Capped != nil:
		// The page says what stopped the turn under the reply, so the agent printing the refusal again is left out.
		shown.Replied = withoutRefusal(shown.Replied)
	}
	shown.Limit = s.limitWords(entry, shown.Capped)
	if calls := callsOf(dir); calls != nil {
		shown.Blocked, shown.Refused = len(calls.Denied), calls.Sites()
	}
	shown.Apps = s.usedApps(entry, dir)
	return shown
}

// withoutRefusal is a reply without the lines where the agent repeats the proxy's refusal.
func withoutRefusal(replied string) string {
	var kept []string
	for _, line := range strings.Split(replied, "\n") {
		if !strings.Contains(line, proxy.Refusal) {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// said is what the harness replied, read from the turn's own transcript. It is
// bounded because a page is not the place to read a megabyte.
func said(dir task.Dir) string {
	if !dir.PlainOut("transcript.log") {
		return ""
	}
	text, err := os.ReadFile(dir.OutFile("transcript.log"))
	if err != nil {
		return ""
	}
	const most = 40 * 1024
	if len(text) > most {
		return "…" + string(text[len(text)-most:])
	}
	return string(text)
}
