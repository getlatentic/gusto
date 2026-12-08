package web

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/getlatentic/gusto/internal/usage"
)

// requestsPath is the console's log of model calls, one line a call.
const requestsPath = "/admin/requests"

// requestsLive is where an open request log hears that new calls were written.
const requestsLive = "/api/usage/live"

// requestsView is the request log: the filters, the calls of one page, and where to page, export and listen.
type requestsView struct {
	Values   url.Values
	Everyone bool
	Facets   usage.Facets
	Building usage.Status
	Rows     []requestRow
	Outcomes []usageState
	Filtered bool
	Clear    string
	Newest   string
	Next     string
	Export   string
	Live     string
}

// requestRow is one call as a line of the log, with what its drawer shows.
type requestRow struct {
	ID, At, AtFull, Outcome               string
	Status, Line                          int
	Person, Agent, Engine, Mark, MarkDark string
	Title, Session, SessionHref, Record   string
	Model, Provider, Key, Translated      string
	In, Out, Cached, Cost, Took           string
	Unpriced                              bool
	Cause, Error, Refused                 string
}

// requestsData is the request log, everyone's calls the latest first, narrowed by the address.
func (s *Server) requestsData(r *http.Request) (map[string]any, error) {
	page := map[string]any{"Base": requestsPath}
	if s.usage.store == nil {
		return page, nil
	}
	query, allowed, err := s.readUsageQuery(r)
	switch {
	case !allowed:
		return nil, failed{http.StatusNotFound, "not found"}
	case err != nil:
		return nil, failed{http.StatusBadRequest, err.Error()}
	}
	view, err := s.viewRequests(r, query)
	if err != nil {
		return nil, failed{http.StatusInternalServerError, "the usage could not be read: " + err.Error()}
	}
	page["Requests"] = view
	return page, nil
}

func (s *Server) viewRequests(r *http.Request, query usageQuery) (requestsView, error) {
	rows, next, err := s.usage.store.Recent(r.Context(), query.Filter, query.Page)
	if err != nil {
		return requestsView{}, err
	}
	person, _ := s.usageScope(r)
	facets, err := s.usageFacets(r, usage.Filter{From: query.Filter.From, To: query.Filter.To, Person: person})
	if err != nil {
		return requestsView{}, err
	}
	view := requestsView{Values: query.Values, Everyone: person == "", Facets: chosenIn(facets, query.Values),
		Building: s.usage.building(), Rows: s.requestRows(rows), Outcomes: outcomesOf(query),
		Filtered: filteredBeyond(query.Values, person, "outcome"), Clear: clearedOf(query.Values, requestsPath, "outcome"),
		Export: query.link("/api/usage.csv", map[string]string{"sort": "", "limit": "", "after": ""})}
	if s.usage.feed != nil {
		view.Live = requestsLive
	}
	if query.Page.After != "" {
		view.Newest = query.link(requestsPath, map[string]string{"after": ""})
	}
	if next != "" {
		view.Next = query.link(requestsPath, map[string]string{"after": string(next)})
	}
	return view, nil
}

// outcomesOf are the views of the log by how a call ended, each keeping the filter.
func outcomesOf(query usageQuery) []usageState {
	chosen := query.Values.Get("outcome")
	view := func(label string, outcome usage.Outcome) usageState {
		return usageState{Label: label, Current: chosen == string(outcome),
			Href: query.link(requestsPath, map[string]string{"outcome": string(outcome), "after": ""})}
	}
	return []usageState{view("All", ""), view("OK", usage.Answered), view("Failed", usage.Failed), view("Refused", usage.Refused)}
}

func (s *Server) requestRows(rows []usage.Row) []requestRow {
	out := make([]requestRow, 0, len(rows))
	for _, row := range rows {
		harness := s.harnessOf(row.Engine)
		line := requestRow{ID: row.Task + ":" + strconv.Itoa(row.Line), At: row.At.Local().Format("2 Jan 15:04:05"),
			AtFull: row.At.Local().Format("2006-01-02 15:04:05 MST"), Outcome: string(row.Of()), Status: row.Status, Line: row.Line,
			Person: s.whoReads(row.Person), Agent: row.Agent, Engine: row.Engine, Mark: logo(harness), MarkDark: logoDark(harness),
			Session: row.Session, SessionHref: "/admin/usage/" + url.PathEscape(row.Session), Record: "/jobs/" + url.PathEscape(row.Task),
			Model: row.Model, Provider: row.Provider, Key: row.Credential, Translated: row.Translated,
			In: tally(row.InputTokens), Out: tally(row.OutputTokens), Cached: tally(row.CachedTokens), Cost: "no price",
			Unpriced: row.USD == nil, Took: tookWords(row.TookMS), Cause: causeOf(row), Error: row.Error, Refused: row.Refused}
		if row.USD != nil {
			line.Cost = headlineUSD(*row.USD)
		}
		if task, found := s.index.Get(row.Task); found {
			line.Title = task.Brief
		}
		out = append(out, line)
	}
	return out
}

// tookWords is how long a call took, in the unit that reads best.
func tookWords(ms int64) string {
	if ms < 1000 {
		return strconv.FormatInt(ms, 10) + " ms"
	}
	return strconv.FormatFloat(float64(ms)/1000, 'f', 1, 64) + " s"
}
