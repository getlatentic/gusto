package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/getlatentic/gusto/internal/datadir"
	"github.com/getlatentic/gusto/internal/taskindex"
	"github.com/getlatentic/gusto/internal/usage"
)

// schemaStep checks or takes one index back to a schema version.
type schemaStep func(ctx context.Context, databaseURL, dir string, to int) error

// indexBack is one index as a rollback sees it: where it is, and how it is checked and taken back.
type indexBack struct {
	index datadir.Index
	place string
	can   schemaStep
	take  schemaStep
}

func indexesBack(where indexes) []indexBack {
	return []indexBack{
		{datadir.UsageIndex, where.usagePlace(), usage.CanRollback, usage.Rollback},
		{datadir.TaskIndex, where.taskPlace(), taskindex.CanRollback, taskindex.Rollback},
	}
}

// canIndexesGoBack says, for every index the release reads, whether it can be taken to the schema the release knows. An
// index the release never reads is left as it is.
func canIndexesGoBack(ctx context.Context, where indexes, release datadir.Release) error {
	var refusals []error
	for _, each := range indexesBack(where) {
		to := release.Indexes[each.index]
		if to == 0 {
			continue
		}
		if err := each.can(ctx, where.url, where.dataDir(), to); err != nil {
			refusals = append(refusals, fmt.Errorf("the %s index at %s: %w", each.index, each.place, err))
		}
	}
	return errors.Join(refusals...)
}

// rollIndexesBack takes every index the release reads to the schema it knows.
func rollIndexesBack(ctx context.Context, where indexes, release datadir.Release) error {
	for _, each := range indexesBack(where) {
		to := release.Indexes[each.index]
		if to == 0 {
			continue
		}
		if err := each.take(ctx, where.url, where.dataDir(), to); err != nil {
			return fmt.Errorf("the %s index at %s: %w", each.index, each.place, err)
		}
		fmt.Printf("the %s index at %s is at schema version %d or below, as %s reads it\n", each.index, each.place, to, release.Name)
	}
	return nil
}
