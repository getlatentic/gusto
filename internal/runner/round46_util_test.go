package runner_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func nowT() time.Time                 { return time.Now() }
func since(t time.Time) time.Duration { return time.Since(t) }
func write0(t *testing.T, p, s string) {
	must(t, os.MkdirAll(filepath.Dir(p), 0o755))
	must(t, os.WriteFile(p, []byte(s), 0o644))
}
