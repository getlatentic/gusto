package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/getlatentic/gusto/internal/usage"
)

// requestCallPath is one call of the request log, with the calls around it in its conversation, for the drawer.
const requestCallPath = requestsPath + "/{call}"

// aroundCall is how many of a conversation's calls the drawer shows on each side of the open one.
const aroundCall = 4

// requestCallData is one call, found whatever page of the log it is on, and its conversation's calls around it. A person who
// reads only their own calls finds only theirs.
func (s *Server) requestCallData(r *http.Request) (map[string]any, error) {
	person, allowed := s.usageScope(r)
	id := r.PathValue("call")
	task, line, named := taskLine(id)
	if s.usage.store == nil || !allowed || !named {
		return nil, failed{http.StatusNotFound, "not found"}
	}
	rows, err := s.usage.store.Around(r.Context(), task, line, usage.Filter{Person: person}, aroundCall)
	switch {
	case errors.Is(err, usage.ErrNotFound):
		return nil, failed{http.StatusNotFound, "the index holds no such call"}
	case err != nil:
		return nil, failed{http.StatusInternalServerError, "the usage could not be read: " + err.Error()}
	}
	around := s.requestRows(rows)
	at := slices.IndexFunc(around, func(row requestRow) bool { return row.ID == id })
	return map[string]any{"Call": around[at], "Around": around}, nil
}

// taskLine reads a call's id, its task and line joined by the last colon.
func taskLine(id string) (string, int, bool) {
	cut := strings.LastIndex(id, ":")
	if cut <= 0 {
		return "", 0, false
	}
	line, err := strconv.Atoi(id[cut+1:])
	return id[:cut], line, err == nil && line >= 0
}
