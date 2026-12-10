package usage_test

import (
	"reflect"
	"testing"

	"github.com/getlatentic/gusto/internal/usage"
)

func recentKeys(t *testing.T, s usage.Store, filter usage.Filter, limit int) []string {
	t.Helper()
	var keys []string
	page := usage.Page{Limit: limit}
	for range 100 {
		rows, next, err := s.Recent(t.Context(), filter, page)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			keys = append(keys, r.Session+"/"+r.Task)
		}
		if next == "" {
			return keys
		}
		page.After = next
	}
	t.Fatal("the pages never ended")
	return nil
}

var recentCases = []contractCase{
	{"recent calls are every session's, the latest first, paged without a gap", func(t *testing.T, s usage.Store) {
		add(t, s, callRow("t1", 0, "a", 10), callRow("t2", 0, "b", 30), callRow("t3", 0, "a", 20), callRow("t4", 0, "c", 40))
		got := recentKeys(t, s, usage.Filter{}, 3)
		if want := []string{"c/t4", "b/t2", "a/t3", "a/t1"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("recent = %v, want %v", got, want)
		}
	}},
	{"a call keeps its error, and an outcome keeps the calls that ended so", func(t *testing.T, s usage.Store) {
		ok := callRow("t-ok", 0, "s", 10)
		slow := callRow("t-err", 0, "s", 20)
		slow.Status, slow.Error = 0, "context deadline exceeded"
		limited := callRow("t-429", 0, "s", 30)
		limited.Status = 429
		capped := callRow("t-cap", 0, "s", 40)
		capped.Status, capped.Refused = 429, "team"
		add(t, s, ok, slow, limited, capped)
		for outcome, want := range map[usage.Outcome][]string{
			usage.Answered: {"s/t-ok"},
			usage.Failed:   {"s/t-429", "s/t-err"},
			usage.Refused:  {"s/t-cap"},
		} {
			if got := recentKeys(t, s, usage.Filter{Outcome: outcome}, 50); !reflect.DeepEqual(got, want) {
				t.Errorf("%s = %v, want %v", outcome, got, want)
			}
		}
		rows, _, err := s.Recent(t.Context(), usage.Filter{Outcome: usage.Failed}, usage.Page{Limit: 1})
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		if rows, _, _ = s.Recent(t.Context(), usage.Filter{Search: "nothing"}, usage.Page{}); len(rows) != 0 {
			t.Errorf("a search for nothing found %v", rows)
		}
		all, _, _ := s.Recent(t.Context(), usage.Filter{}, usage.Page{})
		for _, r := range all {
			if r.Task == "t-err" && r.Error != "context deadline exceeded" {
				t.Errorf("the error read back as %q", r.Error)
			}
		}
	}},
	{"a cursor from another listing is refused", func(t *testing.T, s usage.Store) {
		add(t, s, callRow("t1", 0, "a", 10), callRow("t2", 0, "a", 20))
		_, next, err := s.Calls(t.Context(), "a", usage.Filter{}, usage.Page{Limit: 1})
		if err != nil || next == "" {
			t.Fatal(next, err)
		}
		if _, _, err := s.Recent(t.Context(), usage.Filter{}, usage.Page{After: next}); err == nil {
			t.Error("a sessions cursor was taken by Recent")
		}
	}},
}
