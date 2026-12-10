package usage_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/getlatentic/gusto/internal/usage"
)

func aroundKeys(t *testing.T, s usage.Store, task string, line int, filter usage.Filter, n int) []string {
	t.Helper()
	rows, err := s.Around(t.Context(), task, line, filter, n)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, r := range rows {
		keys = append(keys, r.Task)
	}
	return keys
}

var aroundCases = []contractCase{
	{"a call comes with its session's calls on each side, the latest first", func(t *testing.T, s usage.Store) {
		add(t, s, callRow("t1", 0, "a", 10), callRow("t2", 0, "a", 20), callRow("t3", 0, "a", 30), callRow("t4", 0, "a", 40),
			callRow("t5", 0, "a", 50), callRow("other", 0, "b", 35))
		if got, want := aroundKeys(t, s, "t3", 0, usage.Filter{}, 1), []string{"t4", "t3", "t2"}; !reflect.DeepEqual(got, want) {
			t.Errorf("around t3 = %v, want %v", got, want)
		}
		if got, want := aroundKeys(t, s, "t5", 0, usage.Filter{}, 2), []string{"t5", "t4", "t3"}; !reflect.DeepEqual(got, want) {
			t.Errorf("around the latest = %v, want %v", got, want)
		}
		if got, want := aroundKeys(t, s, "t1", 0, usage.Filter{}, 9), []string{"t5", "t4", "t3", "t2", "t1"}; !reflect.DeepEqual(got, want) {
			t.Errorf("around the first = %v, want %v", got, want)
		}
	}},
	{"calls made in the same instant are ordered by task and line on each side", func(t *testing.T, s usage.Store) {
		add(t, s, callRow("t", 0, "a", 10), callRow("t", 1, "a", 10), callRow("t", 2, "a", 10))
		rows, err := s.Around(t.Context(), "t", 1, usage.Filter{}, 5)
		if err != nil || len(rows) != 3 || rows[0].Line != 2 || rows[1].Line != 1 || rows[2].Line != 0 {
			t.Fatalf("around = %+v, %v", rows, err)
		}
	}},
	{"the filter narrows the call and its neighbours", func(t *testing.T, s usage.Store) {
		mine, theirs, alsoMine := callRow("t1", 0, "a", 10), callRow("t2", 0, "a", 20), callRow("t3", 0, "a", 30)
		mine.Person, theirs.Person, alsoMine.Person = "ada", "bo", "ada"
		add(t, s, mine, theirs, alsoMine)
		if got, want := aroundKeys(t, s, "t1", 0, usage.Filter{Person: "ada"}, 5), []string{"t3", "t1"}; !reflect.DeepEqual(got, want) {
			t.Errorf("around = %v, want %v", got, want)
		}
		if _, err := s.Around(t.Context(), "t2", 0, usage.Filter{Person: "ada"}, 5); !errors.Is(err, usage.ErrNotFound) {
			t.Errorf("someone else's call = %v, want ErrNotFound", err)
		}
	}},
	{"a call the index does not hold is not found", func(t *testing.T, s usage.Store) {
		add(t, s, callRow("t1", 0, "a", 10))
		if _, err := s.Around(t.Context(), "t1", 7, usage.Filter{}, 5); !errors.Is(err, usage.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	}},
}
