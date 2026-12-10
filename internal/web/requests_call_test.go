package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/usage"
)

type requestCallJSON struct {
	Call   struct{ ID, Cause string }
	Around []struct{ ID string }
}

func TestADrawerFindsACallOffThePageWithTheCallsAroundIt(t *testing.T) {
	var rows []usage.Row
	for hour := range 12 {
		rows = append(rows, aCall("task-x", hour, "long-session", alice, hour))
	}
	cut := aCall("other/task:1", 0, "other", alice, 20)
	cut.Status, cut.Error = 0, "read: connection reset by peer"
	here, _ := withUsage(t, append(rows, cut)...)
	var drawer requestCallJSON
	here.data(t, "/admin/requests/"+url.PathEscape("task-x:2"), &drawer)
	var ids []string
	for _, call := range drawer.Around {
		ids = append(ids, call.ID)
	}
	if drawer.Call.ID != "task-x:2" || strings.Join(ids, " ") != "task-x:6 task-x:5 task-x:4 task-x:3 task-x:2 task-x:1 task-x:0" {
		t.Errorf("the drawer read %s around %v", drawer.Call.ID, ids)
	}
	here.data(t, "/admin/requests/"+url.PathEscape("other/task:1:0"), &drawer)
	if drawer.Call.ID != "other/task:1:0" || !strings.Contains(drawer.Call.Cause, "never got an answer") {
		t.Errorf("a task id with a colon and a slash read %+v", drawer.Call)
	}
	for _, id := range []string{"task-x:99", "task-x", "task-x:-1", ":3"} {
		if got := here.ask(t, "GET", "/app/api/admin/requests/"+url.PathEscape(id), nil); got.Code != http.StatusNotFound {
			t.Errorf("%q answered %d", id, got.Code)
		}
	}
}
