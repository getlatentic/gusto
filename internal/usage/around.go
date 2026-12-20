package usage

import (
	"context"
	"database/sql"
	"slices"
	"strings"
)

// Around is the call (task, line) with up to n of its session's calls on each side of it, the latest first, all of them
// matching the filter. A call the index does not hold, or that the filter leaves out, is ErrNotFound.
func (s *store) Around(ctx context.Context, task string, line int, filter Filter, n int) ([]Row, error) {
	conds, args := s.conditions(filter)
	call, err := s.one(ctx, append([]string{"task = ?", "line = ?"}, conds...), append([]any{task, line}, args...))
	if err != nil {
		return nil, err
	}
	conds, args = append([]string{"session = ?"}, conds...), append([]any{call.Session}, args...)
	key := call.key()
	older, err := s.latest(ctx, conds, args, &key, n)
	if err != nil {
		return nil, err
	}
	newer, err := s.earliest(ctx, conds, args, key, n)
	if err != nil {
		return nil, err
	}
	slices.Reverse(newer)
	return append(append(newer, call), older...), nil
}

func (s *store) one(ctx context.Context, conds []string, args []any) (Row, error) {
	var found []Row
	query := `SELECT ` + selectColumns + ` FROM usage_calls WHERE ` + strings.Join(conds, " AND ")
	err := s.query(ctx, s.db, query, args, func(r *sql.Rows) error {
		row, err := scanRow(r)
		found = append(found, row)
		return err
	})
	if err != nil {
		return Row{}, err
	}
	if len(found) == 0 {
		return Row{}, ErrNotFound
	}
	return found[0], nil
}

// earliest reads up to n calls that satisfy the conditions and come before the key in the listing order, the earliest first.
func (s *store) earliest(ctx context.Context, conds []string, args []any, before rowKey, n int) ([]Row, error) {
	conds = append(slices.Clone(conds), "(called_at, task, line) > (?, ?, ?)")
	args = append(slices.Clone(args), s.db.TimeArg(before.at), before.task, before.line, n)
	query := `SELECT ` + selectColumns + ` FROM usage_calls WHERE ` + strings.Join(conds, " AND ") +
		` ORDER BY called_at, task, line LIMIT ?`
	var out []Row
	err := s.query(ctx, s.db, query, args, func(r *sql.Rows) error {
		row, err := scanRow(r)
		out = append(out, row)
		return err
	})
	return out, err
}
