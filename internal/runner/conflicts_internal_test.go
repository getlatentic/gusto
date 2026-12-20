package runner

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestConflictsInTimeGrowsWithTheSquareOfConflicts(t *testing.T) {
	var out strings.Builder
	out.WriteString(strings.Repeat("a", 40) + "\x00")
	n := 30000
	for i := 0; i < n; i++ {
		for stage := 1; stage <= 3; stage++ {
			fmt.Fprintf(&out, "100644 %s %d\td/%03d/f%d.txt\x00", strings.Repeat("a", 40), stage, i%200, i)
		}
	}
	out.WriteString("\x00")
	start := time.Now()
	_, conflicted := conflictsIn([]byte(out.String()))
	took := time.Since(start)
	t.Logf("%d conflicts in %v", len(conflicted), took)
	if took > time.Second {
		t.Errorf("conflictsIn took %v for %d conflicted paths", took, len(conflicted))
	}
}
