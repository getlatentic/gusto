package task_test

import (
	"os"
	"testing"

	"github.com/getlatentic/gusto/pkg/task"
)

// Budget.Check refuses a negative USD cap because nothing can spend under it; the monthly allowance is the same kind of cap.
func TestReview86NegativeMonthlyAllowanceIsRefused(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := os.WriteFile(dir.Spec(), []byte(`{"brief":"x","harness":"h","budget":{"monthUsd":-5}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := task.Read(dir); err == nil {
		t.Fatal("job.json with a monthUsd of -5 was read; usd of -5 is refused")
	}
}
