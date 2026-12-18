package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/spend"
)

// perPage is how many tasks one page of the record shows. The record only
// grows, and a page that draws every task ever run gets slower every day.
const perPage = 50

// figure is one of the counts across the top of the record, and the filter it
// stands for.
type figure struct {
	Label   string
	Count   int
	Href    string
	Current bool
}

// board is the record as a dashboard: what needs a person now, then every
// task the filters let through, a page at a time.
type board struct {
	Figures   []figure
	State     string
	Harness   string
	Harnesses []string
	Runs      []run
	// Days is the page's runs by the day they were asked for, newest first,
	// which is how a log is read.
	Days  []day
	Shown string
	Newer string
	Older string
	// Index is set when the board is read from the index of tasks, which adds search, a person, an order and
	// pages that continue from the last task of the one before.
	Index *indexed
}

// day is one day of the log.
type day struct {
	Named string
	Runs  []run
}

// byDay groups runs, already newest first, under the day each was asked.
func byDay(runs []run, now time.Time) []day {
	var days []day
	for _, each := range runs {
		named := dayName(time.Unix(each.Queued, 0), now)
		if len(days) == 0 || days[len(days)-1].Named != named {
			days = append(days, day{Named: named})
		}
		days[len(days)-1].Runs = append(days[len(days)-1].Runs, each)
	}
	return days
}

func dayName(at, now time.Time) string {
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return "Today"
	case at.Add(24*time.Hour).Format("2006-01-02") == now.Format("2006-01-02"):
		return "Yesterday"
	case y1 == y2:
		return at.Format("Monday 2 January")
	}
	return at.Format("2 January 2006")
}

// lately is how far back the counts across the top look. What is running or
// queued is counted whenever it started, because it is still happening.
const lately = 7 * 24 * time.Hour

// filed is which of the filters a task falls under. An interrupted task did not
// pass, so it is found with the failures.
func filed(state tasks.State) string {
	if state == tasks.Interrupted {
		return string(tasks.Failed)
	}
	return string(state)
}

func (s *Server) board(r *http.Request) board {
	query := r.URL.Query()
	shown := board{State: query.Get("state"), Harness: query.Get("agent_type")}
	if shown.Harness == "" {
		shown.Harness = query.Get("harness")
	}
	all := s.ownTasks(r, s.index.List())
	since := time.Now().Add(-lately).Unix()
	counts := map[string]int{}
	var kept []tasks.Record
	for _, record := range all {
		if !record.State.Done() || record.Queued >= since {
			counts[filed(record.State)]++
		}
		if !slices.Contains(shown.Harnesses, record.Harness) {
			shown.Harnesses = append(shown.Harnesses, record.Harness)
		}
		if (shown.State == "" || filed(record.State) == shown.State) && (shown.Harness == "" || record.Harness == shown.Harness) {
			kept = append(kept, record)
		}
	}
	slices.Sort(shown.Harnesses)
	for _, state := range []tasks.State{tasks.Running, tasks.Queued, tasks.Passed, tasks.Failed} {
		shown.Figures = append(shown.Figures, figure{
			Label: string(state), Count: counts[string(state)],
			Href:    filtered(query, "state", string(state)),
			Current: shown.State == string(state),
		})
	}
	s.page(&shown, kept, query)
	shown.Days = byDay(shown.Runs, time.Now())
	return shown
}

// page cuts one page out of the tasks the filters kept, and says where the
// pages either side of it are.
func (s *Server) page(shown *board, kept []tasks.Record, query url.Values) {
	at, _ := strconv.Atoi(query.Get("page"))
	at = min(max(at, 0), max(len(kept)-1, 0)/perPage)
	from := min(at*perPage, len(kept))
	to := min(from+perPage, len(kept))
	ledger, _ := s.spending()
	for _, record := range kept[from:to] {
		shown.Runs = append(shown.Runs, s.recorded(record, ledger))
	}
	if len(kept) > 0 {
		shown.Shown = strconv.Itoa(from+1) + "–" + strconv.Itoa(to) + " of " + strconv.Itoa(len(kept))
	}
	if at > 0 {
		shown.Newer = filtered(query, "page", strconv.Itoa(at-1))
	}
	if to < len(kept) {
		shown.Older = filtered(query, "page", strconv.Itoa(at+1))
	}
}

// filtered is the page's own address with one filter changed. Asking for the
// filter already on turns it off, and any change but paging starts again at
// the first page.
func filtered(query url.Values, key, value string) string {
	next := url.Values{}
	for name, values := range query {
		next[name] = slices.Clone(values)
	}
	paging := key == "page" || key == "after"
	if !paging {
		next.Del("page")
		next.Del("after")
	}
	switch {
	case value == "" || (next.Get(key) == value && !paging):
		next.Del(key)
	default:
		next.Set(key, value)
	}
	if len(next) == 0 {
		return "/jobs"
	}
	return "/jobs?" + next.Encode()
}

// spentBy is a task's spending as the proxy counted it, when the ledger has
// any: the provider's own count, rather than the harness's claim about itself.
func spentBy(ledger *spend.Ledger, id string) (spend.Tally, bool) {
	if ledger == nil {
		return spend.Tally{}, false
	}
	return ledger.Task(id)
}
